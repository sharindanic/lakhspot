// Package store keeps players and sightings. FileStore is the default
// (local JSON, no account needed); SupabaseStore is used when Supabase
// credentials are configured.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/sharindanic/lakhspot/internal/fsx"
)

var ErrNoPlayer = errors.New("player not found")

type Player struct {
	ID        string `json:"id"`
	Nickname  string `json:"nickname"`
	CreatedAt string `json:"createdAt"`
}

// Sighting is one saved scan. Estimate is the price response as it stood at
// save time, so a later catalogue refresh never rewrites an existing score.
type Sighting struct {
	ID           string          `json:"id"`
	PlayerID     string          `json:"playerId"`
	RequestID    string          `json:"requestId"`
	ModelKey     string          `json:"modelKey"`
	Year         *int            `json:"year"`
	GenerationID string          `json:"generationId,omitempty"`
	Condition    string          `json:"condition,omitempty"`
	Trim         string          `json:"trim,omitempty"`
	IdentifiedBy string          `json:"identifiedBy"` // vision | vision_confirmed | manual
	MaskMode     string          `json:"maskMode"`     // automatic | automatic_edited | manual
	Image        string          `json:"image"`
	Estimate     json.RawMessage `json:"estimate"`
	CreatedAt    string          `json:"createdAt"`
}

type Store interface {
	// EnsurePlayer returns the player, creating it with the given default
	// nickname when it does not exist yet.
	EnsurePlayer(ctx context.Context, id, defaultNickname string) (Player, error)
	SetNickname(ctx context.Context, id, nickname string) (Player, error)
	// AddSighting stores s unless the same player already saved the same
	// RequestID; then the earlier sighting is returned with created=false,
	// so a retried save can never award twice.
	AddSighting(ctx context.Context, s Sighting) (saved Sighting, created bool, err error)
	Snapshot(ctx context.Context) ([]Player, []Sighting, error)
}

type garageFile struct {
	SchemaVersion int        `json:"schemaVersion"`
	Players       []Player   `json:"players"`
	Sightings     []Sighting `json:"sightings"`
}

// FileStore serialises every update behind one mutex and rewrites the file
// atomically, so concurrent saves cannot lose data.
type FileStore struct {
	path string
	mu   sync.Mutex
	data garageFile
}

func OpenFile(path string) (*FileStore, error) {
	fs := &FileStore{path: path, data: garageFile{SchemaVersion: 1, Players: []Player{}, Sightings: []Sighting{}}}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return fs, fsx.WriteJSON(path, fs.data)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &fs.data); err != nil {
		return nil, err
	}
	if fs.data.SchemaVersion != 1 {
		return nil, errors.New("garage file has an unsupported schemaVersion")
	}
	return fs, nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func (fs *FileStore) EnsurePlayer(_ context.Context, id, nick string) (Player, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, p := range fs.data.Players {
		if p.ID == id {
			return p, nil
		}
	}
	p := Player{ID: id, Nickname: nick, CreatedAt: now()}
	fs.data.Players = append(fs.data.Players, p)
	if err := fsx.WriteJSON(fs.path, fs.data); err != nil {
		fs.data.Players = fs.data.Players[:len(fs.data.Players)-1]
		return Player{}, err
	}
	return p, nil
}

func (fs *FileStore) SetNickname(_ context.Context, id, nick string) (Player, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for i, p := range fs.data.Players {
		if p.ID == id {
			old := p.Nickname
			fs.data.Players[i].Nickname = nick
			if err := fsx.WriteJSON(fs.path, fs.data); err != nil {
				fs.data.Players[i].Nickname = old
				return Player{}, err
			}
			return fs.data.Players[i], nil
		}
	}
	return Player{}, ErrNoPlayer
}

func (fs *FileStore) AddSighting(_ context.Context, s Sighting) (Sighting, bool, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, old := range fs.data.Sightings {
		if old.PlayerID == s.PlayerID && old.RequestID == s.RequestID {
			return old, false, nil
		}
	}
	if s.CreatedAt == "" {
		s.CreatedAt = now()
	}
	fs.data.Sightings = append(fs.data.Sightings, s)
	if err := fsx.WriteJSON(fs.path, fs.data); err != nil {
		fs.data.Sightings = fs.data.Sightings[:len(fs.data.Sightings)-1]
		return Sighting{}, false, err
	}
	return s, true, nil
}

func (fs *FileStore) Snapshot(_ context.Context) ([]Player, []Sighting, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]Player(nil), fs.data.Players...), append([]Sighting(nil), fs.data.Sightings...), nil
}
