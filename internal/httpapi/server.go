// Package httpapi is the same-origin JSON API and static file server.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/jpeg"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/skip2/go-qrcode"

	"github.com/sharindanic/lakhspot/internal/catalogue"
	"github.com/sharindanic/lakhspot/internal/game"
	"github.com/sharindanic/lakhspot/internal/pricing"
	"github.com/sharindanic/lakhspot/internal/store"
	"github.com/sharindanic/lakhspot/internal/vision"
)

const (
	cookieName     = "lakhspot_session"
	maxUploadBytes = 10 << 20
	maxImageSide   = 2048
	minImageSide   = 64
	pendingTTL     = time.Hour
)

// JoinURL is one address a phone can open.
type JoinURL struct {
	URL    string `json:"url"`
	Kind   string `json:"kind"` // ip | hostname | localhost
	CertOK bool   `json:"certOk"`
}

type Config struct {
	DataDir  string
	WebDir   string
	HTTPS    bool
	JoinURLs func() []JoinURL
	SetupURL func() string
	Auth     *store.SupabaseAuth // nil = anonymous cookie players
	StoreTag string              // "file" or "supabase", for /api/health
}

type pendingScan struct {
	playerID    string
	file        string
	maskMode    string
	recognition vision.Result
	created     time.Time
}

type Server struct {
	cfg      Config
	cat      *catalogue.Catalogue
	store    store.Store
	sessions *store.Sessions
	vision   *vision.Client

	bookMu  sync.Mutex
	book    *pricing.Book
	bookMod time.Time

	pendMu  sync.Mutex
	pending map[string]*pendingScan
	saveMu  sync.Mutex
}

func New(cfg Config, cat *catalogue.Catalogue, st store.Store, sess *store.Sessions, v *vision.Client) (*Server, error) {
	s := &Server{cfg: cfg, cat: cat, store: st, sessions: sess, vision: v, pending: map[string]*pendingScan{}}
	if err := os.MkdirAll(s.pendingDir(), 0o700); err != nil {
		return nil, err
	}
	// Scans that were never saved do not survive a restart.
	if old, err := os.ReadDir(s.pendingDir()); err == nil {
		for _, f := range old {
			os.Remove(filepath.Join(s.pendingDir(), f.Name()))
		}
	}
	if _, err := s.prices(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) imagesDir() string  { return filepath.Join(s.cfg.DataDir, "images") }
func (s *Server) pendingDir() string { return filepath.Join(s.cfg.DataDir, "images", "pending") }
func (s *Server) bookPath() string {
	return filepath.Join(s.cfg.DataDir, "catalogue", "observations.json")
}

// prices returns the catalogue, reloading it only when the import command
// has rewritten the file. Lookups never leave this machine.
func (s *Server) prices() (*pricing.Book, error) {
	s.bookMu.Lock()
	defer s.bookMu.Unlock()
	var mod time.Time
	if fi, err := os.Stat(s.bookPath()); err == nil {
		mod = fi.ModTime()
	}
	if s.book != nil && mod.Equal(s.bookMod) {
		return s.book, nil
	}
	b, err := pricing.LoadBook(s.bookPath())
	if err != nil {
		if s.book != nil {
			log.Printf("catalogue reload failed, keeping the previous one: %v", err)
			return s.book, nil
		}
		return nil, err
	}
	s.book, s.bookMod = b, mod
	return b, nil
}

// SweepPending deletes unsaved scans older than the TTL.
func (s *Server) SweepPending() {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	for id, p := range s.pending {
		if time.Since(p.created) > pendingTTL {
			os.Remove(p.file)
			delete(s.pending, id)
		}
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("POST /api/me/nickname", s.handleNickname)
	mux.HandleFunc("POST /api/auth/signup", s.handleSignup)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/catalogue", s.handleCatalogue)
	mux.HandleFunc("GET /api/price", s.handlePrice)
	mux.HandleFunc("POST /api/scan", s.handleScan)
	mux.HandleFunc("POST /api/garage", s.handleSave)
	mux.HandleFunc("GET /api/garage", s.handleGarage)
	mux.HandleFunc("GET /api/leaderboard", s.handleLeaderboard)
	mux.HandleFunc("GET /api/images/{name}", s.handleImage)
	mux.HandleFunc("GET /api/join", s.handleJoin)
	mux.HandleFunc("GET /api/qr.png", s.handleQR)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "No such endpoint.") })
	mux.HandleFunc("/", s.handleStatic)
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	// The policy allows this origin only: the page cannot send a photo, or
	// anything else, to any other host.
	const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' blob: data:; media-src 'self' blob:; worker-src 'self' blob:; connect-src 'self'; " +
		"object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(self), geolocation=(), microphone=()")
		next.ServeHTTP(w, r)
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "Send JSON.")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		fail(w, 400, "Could not read the request.")
		return false
	}
	return true
}

func (s *Server) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.cfg.HTTPS, SameSite: http.SameSiteLaxMode})
}

func defaultNick() string { return "Spotter-" + strings.ToUpper(store.RandomID(2)) }

// player resolves the session cookie. With create=true and anonymous mode, a
// browser with no session is issued a fresh player and cookie.
func (s *Server) player(w http.ResponseWriter, r *http.Request, create bool) (store.Player, bool) {
	if c, err := r.Cookie(cookieName); err == nil {
		if id, ok := s.sessions.Lookup(c.Value); ok {
			p, err := s.store.EnsurePlayer(r.Context(), id, defaultNick())
			if err != nil {
				log.Printf("player lookup: %v", err)
				fail(w, 503, "The garage store is not reachable right now.")
				return store.Player{}, false
			}
			return p, true
		}
	}
	if !create || s.cfg.Auth != nil {
		if create {
			return store.Player{}, false // caller reports "not signed in"
		}
		fail(w, 401, "Not signed in.")
		return store.Player{}, false
	}
	p, err := s.store.EnsurePlayer(r.Context(), store.RandomID(8), defaultNick())
	if err != nil {
		fail(w, 500, "Could not create a player.")
		return store.Player{}, false
	}
	if !s.startSession(w, p.ID) {
		return store.Player{}, false
	}
	return p, true
}

func (s *Server) startSession(w http.ResponseWriter, playerID string) bool {
	token, err := s.sessions.Create(playerID)
	if err != nil {
		fail(w, 500, "Could not start a session.")
		return false
	}
	s.setCookie(w, token, 365*24*3600)
	return true
}

func cleanNick(in string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(in) {
		if unicode.IsControl(r) || r == '<' || r == '>' {
			continue
		}
		b.WriteRune(r)
	}
	n := strings.Join(strings.Fields(b.String()), " ")
	if l := len([]rune(n)); l < 1 || l > 20 {
		return "", false
	}
	return n, true
}

// ---- account ----

func (s *Server) authMode() string {
	if s.cfg.Auth != nil {
		return "supabase"
	}
	return "anonymous"
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	rec := &probe{ResponseWriter: w}
	p, ok := s.player(rec, r, true)
	if rec.wrote {
		return
	}
	if !ok {
		writeJSON(w, 200, map[string]any{"authMode": s.authMode(), "authenticated": false, "player": nil})
		return
	}
	writeJSON(w, 200, map[string]any{"authMode": s.authMode(), "authenticated": true, "player": p})
}

// probe lets handleMe tell "no session" apart from an error already written.
type probe struct {
	http.ResponseWriter
	wrote bool
}

func (p *probe) WriteHeader(c int) { p.wrote = true; p.ResponseWriter.WriteHeader(c) }

func (s *Server) handleNickname(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(w, r, false)
	if !ok {
		return
	}
	var in struct {
		Nickname string `json:"nickname"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	nick, ok := cleanNick(in.Nickname)
	if !ok {
		fail(w, 400, "Nickname must be 1 to 20 characters.")
		return
	}
	p, err := s.store.SetNickname(r.Context(), p.ID, nick)
	if err != nil {
		fail(w, 500, "Could not save the nickname.")
		return
	}
	writeJSON(w, 200, map[string]any{"player": p})
}

var reEmail = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) { s.handleAuth(w, r, true) }
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request)  { s.handleAuth(w, r, false) }

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request, signup bool) {
	if s.cfg.Auth == nil {
		fail(w, 404, "Accounts are off: this server uses anonymous players.")
		return
	}
	var in struct {
		Email, Password, Nickname string
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !reEmail.MatchString(in.Email) || len(in.Email) > 200 {
		fail(w, 400, "Enter a valid email address.")
		return
	}
	if len(in.Password) < 8 || len(in.Password) > 72 {
		fail(w, 400, "Password must be 8 to 72 characters.")
		return
	}
	nick := defaultNick()
	if signup {
		n, ok := cleanNick(in.Nickname)
		if !ok {
			fail(w, 400, "Nickname must be 1 to 20 characters.")
			return
		}
		nick = n
		if _, err := s.cfg.Auth.SignUp(r.Context(), in.Email, in.Password); err != nil {
			s.authFail(w, err)
			return
		}
	}
	id, err := s.cfg.Auth.SignIn(r.Context(), in.Email, in.Password)
	if err != nil {
		s.authFail(w, err)
		return
	}
	p, err := s.store.EnsurePlayer(r.Context(), id, nick)
	if err != nil {
		log.Printf("ensure player: %v", err)
		fail(w, 503, "Signed in, but the garage store is not reachable.")
		return
	}
	if !s.startSession(w, p.ID) {
		return
	}
	writeJSON(w, 200, map[string]any{"authMode": "supabase", "authenticated": true, "player": p})
}

func (s *Server) authFail(w http.ResponseWriter, err error) {
	var ae *store.AuthError
	if errors.As(err, &ae) {
		fail(w, 400, ae.Message)
		return
	}
	log.Printf("auth: %v", err)
	fail(w, 503, "Sign-in needs the internet and it is not reachable right now.")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.sessions.Delete(c.Value)
	}
	s.setCookie(w, "", -1)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---- catalogue and prices ----

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ok, detail := s.vision.Ping(r.Context())
	book, _ := s.prices()
	n := 0
	for _, m := range s.cat.Models {
		n += book.Count(m.Key)
	}
	writeJSON(w, 200, map[string]any{
		"ok":        true,
		"authMode":  s.authMode(),
		"store":     s.cfg.StoreTag,
		"ollama":    map[string]any{"ok": ok, "model": s.vision.Model, "detail": detail},
		"catalogue": map[string]any{"dataAsOf": book.DataAsOf, "observations": n},
	})
}

func (s *Server) handleCatalogue(w http.ResponseWriter, r *http.Request) {
	book, _ := s.prices()
	type model struct {
		catalogue.Model
		AdCount int      `json:"adCount"`
		Years   []int    `json:"years"`
		Trims   []string `json:"trims"`
	}
	out := make([]model, len(s.cat.Models))
	for i, m := range s.cat.Models {
		m.Aliases = nil
		out[i] = model{Model: m, AdCount: book.Count(m.Key), Years: book.Years(m.Key), Trims: book.Trims(m.Key)}
	}
	writeJSON(w, 200, map[string]any{"schemaVersion": 1, "dataAsOf": book.DataAsOf, "models": out})
}

var conditions = map[string]bool{"": true, pricing.CondUsed: true, pricing.CondBrandNew: true,
	pricing.CondUnregistered: true, pricing.CondReconditioned: true, pricing.CondUnknown: true}

type refine struct {
	ModelKey     string `json:"modelKey"`
	Year         *int   `json:"year"`
	GenerationID string `json:"generationId"`
	Condition    string `json:"condition"`
	Trim         string `json:"trim"`
}

// estimate validates what the player says they know and prices it.
func (s *Server) estimate(in *refine) (pricing.Estimate, string) {
	m := s.cat.Get(in.ModelKey)
	if m == nil {
		return pricing.Estimate{}, "That model is not in the supported catalogue."
	}
	if in.Year != nil && (*in.Year < 1950 || *in.Year > time.Now().Year()+1) {
		return pricing.Estimate{}, "That year is out of range."
	}
	if !conditions[in.Condition] {
		return pricing.Estimate{}, "Unknown condition."
	}
	in.Trim = strings.TrimSpace(in.Trim)
	if len([]rune(in.Trim)) > 40 {
		return pricing.Estimate{}, "Trim is too long."
	}
	q := pricing.Query{ModelKey: m.Key, Year: in.Year, Condition: in.Condition, Trim: in.Trim}
	var gen *catalogue.Generation
	if in.GenerationID != "" {
		if gen = m.Generation(in.GenerationID); gen == nil {
			return pricing.Estimate{}, "Unknown generation for that model."
		}
		if in.Year != nil && !gen.Contains(*in.Year) {
			gen = nil // the stated year wins over a conflicting generation
		}
	}
	if gen == nil && in.Year != nil {
		gen = m.GenerationForYear(*in.Year)
	}
	in.GenerationID = ""
	if gen != nil {
		in.GenerationID = gen.ID
		q.GenerationID, q.GenFrom, q.GenTo = gen.ID, gen.YearFrom, gen.YearTo
	}
	book, _ := s.prices()
	return book.Estimate(q), ""
}

func (s *Server) handlePrice(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := refine{ModelKey: q.Get("modelKey"), GenerationID: q.Get("generationId"), Condition: q.Get("condition"), Trim: q.Get("trim")}
	if y := q.Get("year"); y != "" {
		v, err := strconv.Atoi(y)
		if err != nil {
			fail(w, 400, "Year must be a number.")
			return
		}
		in.Year = &v
	}
	e, msg := s.estimate(&in)
	if msg != "" {
		fail(w, 400, msg)
		return
	}
	writeJSON(w, 200, e)
}

// ---- scan ----

var maskModes = map[string]bool{"automatic": true, "automatic_edited": true, "manual": true}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(w, r, false)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		fail(w, 413, "The photo is too large.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	// The browser only uploads after the player has reviewed the masks. The
	// server refuses anything that does not declare that review.
	if r.FormValue("reviewed") != "true" || !maskModes[r.FormValue("maskMode")] {
		fail(w, 400, "Upload refused: the photo was not sent through plate review.")
		return
	}
	f, _, err := r.FormFile("image")
	if err != nil {
		fail(w, 400, "No photo in the upload.")
		return
	}
	defer f.Close()
	cfg, err := jpeg.DecodeConfig(f)
	if err != nil {
		fail(w, 400, "The upload is not a JPEG image.")
		return
	}
	if cfg.Width > maxImageSide || cfg.Height > maxImageSide || cfg.Width < minImageSide || cfg.Height < minImageSide {
		fail(w, 400, "The photo has an unsupported size.")
		return
	}
	if _, err := f.Seek(0, 0); err != nil {
		fail(w, 500, "Could not read the photo.")
		return
	}
	img, err := jpeg.Decode(f)
	if err != nil {
		fail(w, 400, "The photo could not be decoded.")
		return
	}
	// Re-encode from pixels: whatever the upload carried besides pixels
	// (EXIF, GPS, comments, trailing bytes) cannot reach disk or the model.
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		fail(w, 500, "Could not process the photo.")
		return
	}
	scanID := store.RandomID(8)
	file := filepath.Join(s.pendingDir(), scanID+".jpg")
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		fail(w, 500, "Could not store the photo.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	rec := s.vision.Identify(ctx, buf.Bytes())

	s.pendMu.Lock()
	s.pending[scanID] = &pendingScan{playerID: p.ID, file: file, maskMode: r.FormValue("maskMode"), recognition: rec, created: time.Now()}
	s.pendMu.Unlock()
	writeJSON(w, 200, map[string]any{"scanId": scanID, "recognition": rec,
		"image": map[string]int{"width": cfg.Width, "height": cfg.Height, "bytes": buf.Len()}})
}

// ---- garage ----

var reRequestID = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(w, r, false)
	if !ok {
		return
	}
	var in struct {
		ScanID    string `json:"scanId"`
		RequestID string `json:"requestId"`
		refine
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !reRequestID.MatchString(in.RequestID) {
		fail(w, 400, "Missing request id.")
		return
	}
	// One save at a time: a double tap or a network retry is answered from
	// the first save instead of racing it.
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	players, sightings, err := s.store.Snapshot(r.Context())
	if err != nil {
		log.Printf("snapshot: %v", err)
		fail(w, 503, "The garage store is not reachable right now.")
		return
	}
	_ = players
	for _, old := range sightings {
		if old.PlayerID == p.ID && old.RequestID == in.RequestID {
			s.saved(w, p.ID, old, false, sightings)
			return
		}
	}
	s.pendMu.Lock()
	pend := s.pending[in.ScanID]
	s.pendMu.Unlock()
	if pend == nil || pend.playerID != p.ID {
		fail(w, 410, "That scan has expired. Scan the car again.")
		return
	}
	if pend.recognition.Status == vision.StatusNotACar {
		fail(w, 422, "That photo was not recognised as a car, so it cannot be collected.")
		return
	}
	est, msg := s.estimate(&in.refine)
	if msg != "" {
		fail(w, 400, msg)
		return
	}
	estRaw, _ := json.Marshal(est)

	by := "manual"
	for i, c := range pend.recognition.Candidates {
		if c.ModelKey == in.ModelKey {
			by = "vision_confirmed"
			if i == 0 && pend.recognition.Status == vision.StatusIdentified {
				by = "vision"
			}
		}
	}
	id := store.RandomID(8)
	final := filepath.Join(s.imagesDir(), id+".jpg")
	if err := os.Rename(pend.file, final); err != nil {
		fail(w, 500, "Could not keep the photo.")
		return
	}
	sg, created, err := s.store.AddSighting(r.Context(), store.Sighting{
		ID: id, PlayerID: p.ID, RequestID: in.RequestID, ModelKey: in.ModelKey, Year: in.Year,
		GenerationID: in.GenerationID, Condition: in.Condition, Trim: in.Trim, IdentifiedBy: by,
		MaskMode: pend.maskMode, Image: id + ".jpg", Estimate: estRaw,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil || !created {
		os.Rename(final, pend.file) // keep the scan so the player can retry
		if err != nil {
			log.Printf("add sighting: %v", err)
			fail(w, 503, "Could not save to the garage. Try again.")
			return
		}
	} else {
		s.pendMu.Lock()
		delete(s.pending, in.ScanID)
		s.pendMu.Unlock()
		sightings = append(sightings, sg)
	}
	s.saved(w, p.ID, sg, created, sightings)
}

func (s *Server) saved(w http.ResponseWriter, playerID string, sg store.Sighting, created bool, all []store.Sighting) {
	g := game.BuildGarage(playerID, all)
	game.Decorate(&g, s.look)
	// Badges this save unlocked: compare with the garage without this sighting.
	var rest []store.Sighting
	for _, x := range all {
		if x.ID != sg.ID {
			rest = append(rest, x)
		}
	}
	prev := game.BuildGarage(playerID, rest)
	game.Decorate(&prev, s.look)
	newBadges := []game.Badge{}
	if created {
		newBadges = game.NewBadges(prev, g)
	}
	newModel := false
	for _, e := range g.Entries {
		if e.Scoring.ID == sg.ID {
			newModel = true
		}
	}
	writeJSON(w, 200, map[string]any{"sighting": sg, "created": created, "newModel": newModel, "newBadges": newBadges, "garage": g})
}

// look tells the game a model's make and rarity tier.
func (s *Server) look(key string) game.Info {
	if m := s.cat.Get(key); m != nil {
		return game.Info{Make: m.Make, Rarity: m.Rarity}
	}
	return game.Info{}
}

func (s *Server) handleGarage(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(w, r, false)
	if !ok {
		return
	}
	_, sightings, err := s.store.Snapshot(r.Context())
	if err != nil {
		fail(w, 503, "The garage store is not reachable right now.")
		return
	}
	g := game.BuildGarage(p.ID, sightings)
	game.Decorate(&g, s.look)
	writeJSON(w, 200, g)
}

func (s *Server) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(w, r, false)
	if !ok {
		return
	}
	players, sightings, err := s.store.Snapshot(r.Context())
	if err != nil {
		fail(w, 503, "The garage store is not reachable right now.")
		return
	}
	writeJSON(w, 200, map[string]any{"rows": game.Leaderboard(players, sightings, p.ID, s.look)})
}

var reImage = regexp.MustCompile(`^[a-f0-9]{16}\.jpg$`)

// handleImage serves a masked photo to the player who took it, and no one else.
func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	p, ok := s.player(w, r, false)
	if !ok {
		return
	}
	name := r.PathValue("name")
	if !reImage.MatchString(name) {
		fail(w, 404, "No such photo.")
		return
	}
	_, sightings, err := s.store.Snapshot(r.Context())
	if err != nil {
		fail(w, 503, "The garage store is not reachable right now.")
		return
	}
	for _, sg := range sightings {
		if sg.Image == name && sg.PlayerID == p.ID {
			w.Header().Set("Cache-Control", "private, max-age=86400")
			w.Header().Set("Content-Type", "image/jpeg")
			http.ServeFile(w, r, filepath.Join(s.imagesDir(), name))
			return
		}
	}
	fail(w, 404, "No such photo.")
}

// ---- join ----

func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	urls := s.cfg.JoinURLs()
	primary := ""
	for _, u := range urls {
		if u.Kind == "ip" {
			primary = u.URL
			break
		}
	}
	writeJSON(w, 200, map[string]any{"urls": urls, "primary": primary, "setupUrl": s.cfg.SetupURL(), "https": s.cfg.HTTPS})
}

// handleQR renders the join address as a QR code. The image is generated on
// the Mac; it only ever encodes this server's own LAN address.
func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	target := ""
	for _, u := range s.cfg.JoinURLs() {
		if u.Kind == "ip" {
			target = u.URL
			break
		}
	}
	if target == "" {
		fail(w, 404, "The Mac has no Wi-Fi address to share yet.")
		return
	}
	png, err := qrcode.Encode(target, qrcode.Medium, 640)
	if err != nil {
		fail(w, 500, "Could not draw the QR code.")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

// ---- static frontend ----

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		fail(w, 405, "Method not allowed.")
		return
	}
	clean := filepath.Clean("/" + r.URL.Path)
	path := filepath.Join(s.cfg.WebDir, clean)
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		if filepath.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		path = filepath.Join(s.cfg.WebDir, "index.html")
		if _, err := os.Stat(path); err != nil {
			http.Error(w, "The frontend is not built yet. Run: npm --prefix web run build", 503)
			return
		}
	}
	switch filepath.Ext(path) {
	case ".wasm":
		w.Header().Set("Content-Type", "application/wasm")
	case ".mjs", ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".onnx":
		w.Header().Set("Content-Type", "application/octet-stream")
	case ".webmanifest":
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	if strings.HasPrefix(clean, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFile(w, r, path)
}
