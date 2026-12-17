package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SupabaseStore keeps players and sightings in a Supabase Postgres database
// through its REST (PostgREST) API. The secret key stays on this machine;
// browsers never talk to Supabase directly. Schema: supabase/schema.sql.
type SupabaseStore struct {
	base string // https://<ref>.supabase.co
	key  string // secret / service_role key
	http *http.Client
}

func OpenSupabase(baseURL, secretKey string) *SupabaseStore {
	return &SupabaseStore{base: strings.TrimRight(baseURL, "/"), key: secretKey, http: &http.Client{Timeout: 15 * time.Second}}
}

type sbPlayer struct {
	ID        string `json:"id"`
	Nickname  string `json:"nickname"`
	CreatedAt string `json:"created_at,omitempty"`
}

type sbSighting struct {
	ID           string          `json:"id"`
	PlayerID     string          `json:"player_id"`
	RequestID    string          `json:"request_id"`
	ModelKey     string          `json:"model_key"`
	Year         *int            `json:"year"`
	GenerationID string          `json:"generation_id"`
	Condition    string          `json:"condition"`
	Trim         string          `json:"trim"`
	IdentifiedBy string          `json:"identified_by"`
	MaskMode     string          `json:"mask_mode"`
	Image        string          `json:"image"`
	Estimate     json.RawMessage `json:"estimate"`
	CreatedAt    string          `json:"created_at,omitempty"`
}

func (r sbSighting) out() Sighting {
	return Sighting{ID: r.ID, PlayerID: r.PlayerID, RequestID: r.RequestID, ModelKey: r.ModelKey, Year: r.Year,
		GenerationID: r.GenerationID, Condition: r.Condition, Trim: r.Trim, IdentifiedBy: r.IdentifiedBy,
		MaskMode: r.MaskMode, Image: r.Image, Estimate: r.Estimate, CreatedAt: r.CreatedAt}
}

func (s *SupabaseStore) do(ctx context.Context, method, path, prefer string, body, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+"/rest/v1/"+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", s.key)
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Content-Type", "application/json")
	if prefer != "" {
		req.Header.Set("Prefer", prefer)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("supabase: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("supabase %s %s: HTTP %d: %s", method, strings.SplitN(path, "?", 2)[0], resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (s *SupabaseStore) getPlayer(ctx context.Context, id string) (*Player, error) {
	var rows []sbPlayer
	if err := s.do(ctx, "GET", "players?select=*&id=eq."+url.QueryEscape(id), "", nil, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &Player{ID: rows[0].ID, Nickname: rows[0].Nickname, CreatedAt: rows[0].CreatedAt}, nil
}

func (s *SupabaseStore) EnsurePlayer(ctx context.Context, id, nick string) (Player, error) {
	if p, err := s.getPlayer(ctx, id); err != nil || p != nil {
		if err != nil {
			return Player{}, err
		}
		return *p, nil
	}
	// ignore-duplicates makes two first requests racing each other safe.
	if err := s.do(ctx, "POST", "players?on_conflict=id", "resolution=ignore-duplicates", sbPlayer{ID: id, Nickname: nick}, nil); err != nil {
		return Player{}, err
	}
	p, err := s.getPlayer(ctx, id)
	if err != nil {
		return Player{}, err
	}
	if p == nil {
		return Player{}, ErrNoPlayer
	}
	return *p, nil
}

func (s *SupabaseStore) SetNickname(ctx context.Context, id, nick string) (Player, error) {
	var rows []sbPlayer
	err := s.do(ctx, "PATCH", "players?id=eq."+url.QueryEscape(id), "return=representation", map[string]string{"nickname": nick}, &rows)
	if err != nil {
		return Player{}, err
	}
	if len(rows) == 0 {
		return Player{}, ErrNoPlayer
	}
	return Player{ID: rows[0].ID, Nickname: rows[0].Nickname, CreatedAt: rows[0].CreatedAt}, nil
}

func (s *SupabaseStore) AddSighting(ctx context.Context, in Sighting) (Sighting, bool, error) {
	row := sbSighting{ID: in.ID, PlayerID: in.PlayerID, RequestID: in.RequestID, ModelKey: in.ModelKey, Year: in.Year,
		GenerationID: in.GenerationID, Condition: in.Condition, Trim: in.Trim, IdentifiedBy: in.IdentifiedBy,
		MaskMode: in.MaskMode, Image: in.Image, Estimate: in.Estimate}
	var rows []sbSighting
	// The table has a unique (player_id, request_id): a retried save inserts
	// nothing and returns no row, and the original is then fetched.
	err := s.do(ctx, "POST", "sightings?on_conflict=player_id,request_id", "resolution=ignore-duplicates,return=representation", row, &rows)
	if err != nil {
		return Sighting{}, false, err
	}
	if len(rows) == 1 {
		return rows[0].out(), true, nil
	}
	q := "sightings?select=*&player_id=eq." + url.QueryEscape(in.PlayerID) + "&request_id=eq." + url.QueryEscape(in.RequestID)
	if err := s.do(ctx, "GET", q, "", nil, &rows); err != nil {
		return Sighting{}, false, err
	}
	if len(rows) == 0 {
		return Sighting{}, false, fmt.Errorf("supabase: sighting was neither inserted nor found")
	}
	return rows[0].out(), false, nil
}

func (s *SupabaseStore) Snapshot(ctx context.Context) ([]Player, []Sighting, error) {
	var ps []sbPlayer
	if err := s.do(ctx, "GET", "players?select=*&order=created_at.asc&limit=10000", "", nil, &ps); err != nil {
		return nil, nil, err
	}
	var ss []sbSighting
	if err := s.do(ctx, "GET", "sightings?select=*&order=created_at.asc&limit=100000", "", nil, &ss); err != nil {
		return nil, nil, err
	}
	players := make([]Player, len(ps))
	for i, p := range ps {
		players[i] = Player{ID: p.ID, Nickname: p.Nickname, CreatedAt: p.CreatedAt}
	}
	sightings := make([]Sighting, len(ss))
	for i, r := range ss {
		sightings[i] = r.out()
	}
	return players, sightings, nil
}

// SupabaseAuth signs players up and in with Supabase Auth (email+password).
type SupabaseAuth struct {
	base, anonKey, secretKey string
	http                     *http.Client
}

func OpenSupabaseAuth(baseURL, anonKey, secretKey string) *SupabaseAuth {
	return &SupabaseAuth{strings.TrimRight(baseURL, "/"), anonKey, secretKey, &http.Client{Timeout: 15 * time.Second}}
}

// AuthError carries a message that is safe to show the player.
type AuthError struct{ Message string }

func (e *AuthError) Error() string { return e.Message }

func (a *SupabaseAuth) call(ctx context.Context, path, key string, body any) (map[string]any, int, error) {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", a.base+"/auth/v1/"+path, bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("apikey", key)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("supabase auth: %w", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	return out, resp.StatusCode, nil
}

func authMessage(out map[string]any, fallback string) string {
	for _, k := range []string{"msg", "error_description", "message"} {
		if v, ok := out[k].(string); ok && v != "" {
			return v
		}
	}
	return fallback
}

// SignUp creates a confirmed account, so no confirmation email is needed.
func (a *SupabaseAuth) SignUp(ctx context.Context, email, password string) (userID string, err error) {
	out, code, err := a.call(ctx, "admin/users", a.secretKey, map[string]any{"email": email, "password": password, "email_confirm": true})
	if err != nil {
		return "", err
	}
	if code >= 300 {
		return "", &AuthError{authMessage(out, "Could not create the account.")}
	}
	id, _ := out["id"].(string)
	if id == "" {
		return "", fmt.Errorf("supabase auth: sign-up returned no user id")
	}
	return id, nil
}

func (a *SupabaseAuth) SignIn(ctx context.Context, email, password string) (userID string, err error) {
	out, code, err := a.call(ctx, "token?grant_type=password", a.anonKey, map[string]any{"email": email, "password": password})
	if err != nil {
		return "", err
	}
	if code >= 300 {
		return "", &AuthError{authMessage(out, "Wrong email or password.")}
	}
	user, _ := out["user"].(map[string]any)
	id, _ := user["id"].(string)
	if id == "" {
		return "", fmt.Errorf("supabase auth: sign-in returned no user id")
	}
	return id, nil
}
