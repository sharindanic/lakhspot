package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sharindanic/lakhspot/internal/catalogue"
	"github.com/sharindanic/lakhspot/internal/fsx"
	"github.com/sharindanic/lakhspot/internal/pricing"
	"github.com/sharindanic/lakhspot/internal/store"
	"github.com/sharindanic/lakhspot/internal/vision"
)

type world struct {
	t      *testing.T
	dir    string
	answer string // what the fake Ollama says next
	ollama *httptest.Server
	app    *httptest.Server
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, dir: t.TempDir()}
	w.ollama = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		json.NewEncoder(rw).Encode(map[string]any{"message": map[string]any{"content": w.answer}})
	}))
	t.Cleanup(w.ollama.Close)
	used := pricing.CondUsed
	y := 2015
	var obs []pricing.Observation
	for i, p := range []int64{6_000_000, 6_400_000, 6_800_000, 7_200_000} {
		obs = append(obs, pricing.Observation{Source: "Fixture", SourceID: string(rune('a' + i)), ModelKey: "suzuki-wagon-r", Year: &y, Condition: &used, PriceLkr: p, ObservedOn: "2026-11-23"})
	}
	if err := fsx.WriteJSON(filepath.Join(w.dir, "catalogue", "observations.json"), pricing.File{SchemaVersion: 1, DataAsOf: "2026-11-23", Observations: obs}); err != nil {
		t.Fatal(err)
	}
	w.start(w.ollama.URL)
	return w
}

// start (re)creates the app from the same data directory, like a restart.
func (w *world) start(ollamaURL string) {
	if w.app != nil {
		w.app.Close()
	}
	cat, _ := catalogue.Load()
	st, err := store.OpenFile(filepath.Join(w.dir, "garage.json"))
	if err != nil {
		w.t.Fatal(err)
	}
	sess, _ := store.OpenSessions(filepath.Join(w.dir, "sessions.json"))
	s, err := New(Config{DataDir: w.dir, WebDir: w.dir, StoreTag: "file",
		JoinURLs: func() []JoinURL { return []JoinURL{{URL: "https://192.168.1.5:8443", Kind: "ip", CertOK: true}} },
		SetupURL: func() string { return "" }}, cat, st, sess, vision.New(ollamaURL, "gemma3:4b", cat))
	if err != nil {
		w.t.Fatal(err)
	}
	w.app = httptest.NewServer(s.Handler())
	w.t.Cleanup(w.app.Close)
}

type browser struct {
	w *world
	c *http.Client
}

func (w *world) browser() *browser {
	jar, _ := cookiejar.New(nil)
	b := &browser{w, &http.Client{Jar: jar}}
	b.json("GET", "/api/me", nil, 200)
	return b
}

func (b *browser) json(method, path string, body any, want int) map[string]any {
	b.w.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, b.w.app.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// httptest servers get a fresh port after a restart; carry cookies over.
	for _, c := range b.c.Jar.Cookies(req.URL) {
		_ = c
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.w.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		b.w.t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	var out map[string]any
	json.Unmarshal(raw, &out)
	return out
}

// photo is a JPEG that carries an EXIF block with a GPS marker, as a camera
// file would, to prove the server keeps pixels only.
func photo() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for i := range img.Pix {
		img.Pix[i] = 180
	}
	for x := 100; x < 220; x++ {
		for y := 150; y < 190; y++ {
			img.Set(x, y, color.Black)
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, nil)
	raw := buf.Bytes()
	payload := []byte("Exif\x00\x00GPSLatitude=6.9271;Plate=CAB-1234")
	seg := append([]byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}, payload...)
	return append(append(append([]byte{}, raw[:2]...), seg...), raw[2:]...)
}

func (b *browser) scan(fields map[string]string, want int) map[string]any {
	b.w.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("image", "scan.jpg")
	fw.Write(photo())
	mw.Close()
	req, _ := http.NewRequest("POST", b.w.app.URL+"/api/scan", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := b.c.Do(req)
	if err != nil {
		b.w.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		b.w.t.Fatalf("scan = %d, want %d: %s", resp.StatusCode, want, raw)
	}
	var out map[string]any
	json.Unmarshal(raw, &out)
	return out
}

var reviewed = map[string]string{"reviewed": "true", "maskMode": "automatic"}

func wagonR(conf string) string {
	return `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"suzuki-wagon-r","confidence":` + conf + `}]}`
}

func TestFullGameFlow(t *testing.T) {
	w := newWorld(t)
	a, b := w.browser(), w.browser()
	a.json("POST", "/api/me/nickname", map[string]string{"nickname": "Amal"}, 200)
	b.json("POST", "/api/me/nickname", map[string]string{"nickname": "Bhagya"}, 200)

	// An upload that skipped plate review is refused.
	a.scan(map[string]string{"maskMode": "automatic"}, 400)
	a.scan(map[string]string{"reviewed": "true", "maskMode": "none"}, 400)

	// Player A: a priced Wagon R, then the same model again, then a Yaris.
	w.answer = wagonR("0.9")
	sc := a.scan(reviewed, 200)
	if sc["recognition"].(map[string]any)["status"] != "identified" {
		t.Fatalf("recognition: %v", sc["recognition"])
	}
	save := map[string]any{"scanId": sc["scanId"], "requestId": "req-00000001", "modelKey": "suzuki-wagon-r", "year": 2015}
	r1 := a.json("POST", "/api/garage", save, 200)
	if r1["created"] != true || r1["newModel"] != true {
		t.Fatalf("first save: %v", r1)
	}
	sg := r1["sighting"].(map[string]any)
	est := sg["estimate"].(map[string]any)
	if est["status"] != "ok" || est["medianLkr"].(float64) != 6_600_000 || est["sampleCount"].(float64) != 4 || est["basis"] != "asking_price" || sg["identifiedBy"] != "vision" {
		t.Fatalf("estimate snapshot: %v", sg)
	}
	// Retry of the same save (lost response): no second award.
	r1b := a.json("POST", "/api/garage", save, 200)
	if r1b["created"] != false || r1b["sighting"].(map[string]any)["id"] != sg["id"] {
		t.Fatalf("retry must return the first save: %v", r1b)
	}
	// Repeat scan of the same model: a sighting, but no new model or value.
	sc = a.scan(reviewed, 200)
	r2 := a.json("POST", "/api/garage", map[string]any{"scanId": sc["scanId"], "requestId": "req-00000002", "modelKey": "suzuki-wagon-r", "year": 2015}, 200)
	g := r2["garage"].(map[string]any)
	if r2["newModel"] != false || g["uniqueModels"].(float64) != 1 || g["sightingCount"].(float64) != 2 || g["garageValueLkr"].(float64) != 6_600_000 {
		t.Fatalf("repeat scan: %v", r2)
	}
	// Unknown result: the player picks Yaris by hand; it has no price data.
	w.answer = `{"isCar":true,"unknown":true,"candidates":[]}`
	sc = a.scan(reviewed, 200)
	if sc["recognition"].(map[string]any)["status"] != "unknown" {
		t.Fatalf("want unknown: %v", sc)
	}
	a.json("POST", "/api/garage", map[string]any{"scanId": sc["scanId"], "requestId": "req-00000003", "modelKey": "ford-nonsense"}, 400)
	r3 := a.json("POST", "/api/garage", map[string]any{"scanId": sc["scanId"], "requestId": "req-00000003", "modelKey": "toyota-yaris"}, 200)
	y := r3["sighting"].(map[string]any)
	ye := y["estimate"].(map[string]any)
	if y["identifiedBy"] != "manual" || ye["status"] != "insufficient_data" || ye["sampleCount"].(float64) != 0 || ye["medianLkr"] != nil {
		t.Fatalf("yaris must be collected unpriced, never as a Vitz: %v", y)
	}
	g = r3["garage"].(map[string]any)
	if g["uniqueModels"].(float64) != 2 || g["pricedEntries"].(float64) != 1 {
		t.Fatalf("garage after yaris: %v", g)
	}

	// A non-car photo cannot be collected, even by manual choice.
	w.answer = `{"isCar":false,"unknown":false,"candidates":[]}`
	sc = b.scan(reviewed, 200)
	b.json("POST", "/api/garage", map[string]any{"scanId": sc["scanId"], "requestId": "req-0000000b", "modelKey": "toyota-yaris"}, 422)
	// A's scan id is useless to B.
	w.answer = wagonR("0.9")
	scA := a.scan(reviewed, 200)
	b.json("POST", "/api/garage", map[string]any{"scanId": scA["scanId"], "requestId": "req-0000000c", "modelKey": "suzuki-wagon-r"}, 410)
	// Player B saves one model (ambiguous: needs confirmation).
	w.answer = wagonR("0.5")
	sc = b.scan(reviewed, 200)
	if sc["recognition"].(map[string]any)["status"] != "ambiguous" {
		t.Fatalf("want ambiguous: %v", sc)
	}
	rb := b.json("POST", "/api/garage", map[string]any{"scanId": sc["scanId"], "requestId": "req-0000000d", "modelKey": "suzuki-wagon-r"}, 200)
	if rb["sighting"].(map[string]any)["identifiedBy"] != "vision_confirmed" {
		t.Fatalf("B: %v", rb)
	}

	check := func(br *browser, who string) {
		rows := br.json("GET", "/api/leaderboard", nil, 200)["rows"].([]any)
		if len(rows) != 2 {
			t.Fatalf("%s sees %d rows", who, len(rows))
		}
		r0, r1 := rows[0].(map[string]any), rows[1].(map[string]any)
		if r0["nickname"] != "Amal" || r0["rank"].(float64) != 1 || r0["uniqueModels"].(float64) != 2 ||
			r1["nickname"] != "Bhagya" || r1["rank"].(float64) != 2 || r1["uniqueModels"].(float64) != 1 {
			t.Fatalf("%s leaderboard: %v", who, rows)
		}
	}
	check(a, "A")
	check(b, "B")

	// The stored photo holds pixels only, and only its owner can fetch it.
	name := sg["image"].(string)
	stored, err := os.ReadFile(filepath.Join(w.dir, "images", name))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"Exif", "GPS", "CAB-1234"} {
		if bytes.Contains(stored, []byte(leak)) {
			t.Errorf("stored photo still contains %q", leak)
		}
	}
	if !bytes.Contains(photo(), []byte("CAB-1234")) {
		t.Fatal("fixture should carry metadata")
	}
	a.json("GET", "/api/images/"+name, nil, 200)
	b.json("GET", "/api/images/"+name, nil, 404)
	if left, _ := os.ReadDir(filepath.Join(w.dir, "images", "pending")); len(left) != 2 {
		t.Errorf("expected the 2 unsaved scans in pending, found %d", len(left))
	}

	// Refreshing the catalogue must not rewrite a saved score.
	y2015 := 2015
	used := pricing.CondUsed
	var obs []pricing.Observation
	for i := 0; i < 4; i++ {
		obs = append(obs, pricing.Observation{Source: "New", SourceID: string(rune('p' + i)), ModelKey: "suzuki-wagon-r", Year: &y2015, Condition: &used, PriceLkr: 9_000_000, ObservedOn: "2027-01-05"})
	}
	time.Sleep(20 * time.Millisecond)
	fsx.WriteJSON(filepath.Join(w.dir, "catalogue", "observations.json"), pricing.File{SchemaVersion: 1, DataAsOf: "2027-01-05", Observations: obs})
	now := time.Now().Add(time.Second)
	os.Chtimes(filepath.Join(w.dir, "catalogue", "observations.json"), now, now)
	fresh := a.json("GET", "/api/price?modelKey=suzuki-wagon-r&year=2015", nil, 200)
	if fresh["medianLkr"].(float64) != 9_000_000 || fresh["dataAsOf"] != "2027-01-05" {
		t.Fatalf("refreshed price: %v", fresh)
	}
	if v := a.json("GET", "/api/garage", nil, 200)["garageValueLkr"].(float64); v != 6_600_000 {
		t.Fatalf("garage value changed to %v after a catalogue refresh", v)
	}

	// Restart with Ollama gone: everything persists; scans degrade honestly.
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	oldURL := w.app.URL
	w.start(deadURL)
	moveCookies(t, a, oldURL, w.app.URL)
	me := a.json("GET", "/api/me", nil, 200)
	if me["player"].(map[string]any)["nickname"] != "Amal" {
		t.Fatalf("session or nickname lost across restart: %v", me)
	}
	if g := a.json("GET", "/api/garage", nil, 200); g["uniqueModels"].(float64) != 2 || g["sightingCount"].(float64) != 3 {
		t.Fatalf("garage lost across restart: %v", g)
	}
	h := a.json("GET", "/api/health", nil, 200)
	if h["ollama"].(map[string]any)["ok"] != false {
		t.Fatalf("health should report Ollama down: %v", h)
	}
	sc = a.scan(reviewed, 200)
	if sc["recognition"].(map[string]any)["status"] != "unavailable" {
		t.Fatalf("want unavailable: %v", sc)
	}
	rm := a.json("POST", "/api/garage", map[string]any{"scanId": sc["scanId"], "requestId": "req-00000009", "modelKey": "honda-fit"}, 200)
	if rm["sighting"].(map[string]any)["identifiedBy"] != "manual" || rm["newModel"] != true {
		t.Fatalf("manual save with Ollama down: %v", rm)
	}
}

func moveCookies(t *testing.T, b *browser, from, to string) {
	reqFrom, _ := http.NewRequest("GET", from, nil)
	reqTo, _ := http.NewRequest("GET", to, nil)
	b.c.Jar.SetCookies(reqTo.URL, b.c.Jar.Cookies(reqFrom.URL))
}

func TestPriceEndpointContract(t *testing.T) {
	w := newWorld(t)
	a := w.browser()
	got := a.json("GET", "/api/price?modelKey=toyota-yaris", nil, 200)
	want := map[string]any{"modelKey": "toyota-yaris", "currency": "LKR", "basis": "asking_price", "status": "insufficient_data",
		"year": nil, "medianLkr": nil, "lowLkr": nil, "highLkr": nil, "sampleCount": float64(0), "dataAsOf": "2026-11-23"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	a.json("GET", "/api/price?modelKey=tesla-cybertruck", nil, 400)
	// No session, no API.
	resp, _ := http.Get(w.app.URL + "/api/garage")
	if resp.StatusCode != 401 {
		t.Errorf("garage without a session = %d", resp.StatusCode)
	}
	resp, _ = http.Get(w.app.URL + "/api/qr.png")
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.HasPrefix(string(raw), "\x89PNG") {
		t.Errorf("qr: %d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self'") {
		t.Errorf("missing CSP: %q", csp)
	}
}
