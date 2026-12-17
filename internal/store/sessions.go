package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"

	"github.com/sharindanic/lakhspot/internal/fsx"
)

// Sessions maps opaque cookie tokens to player ids. Only a SHA-256 of each
// token is written to disk, so the file cannot be replayed as cookies.
type Sessions struct {
	path string
	mu   sync.Mutex
	data sessionFile
}

type sessionFile struct {
	SchemaVersion int               `json:"schemaVersion"`
	Sessions      map[string]string `json:"sessions"` // token hash -> player id
}

func OpenSessions(path string) (*Sessions, error) {
	s := &Sessions{path: path, data: sessionFile{SchemaVersion: 1, Sessions: map[string]string{}}}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, err
	}
	if s.data.Sessions == nil {
		s.data.Sessions = map[string]string{}
	}
	return s, nil
}

func RandomID(bytes int) string {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Create issues a new token for playerID.
func (s *Sessions) Create(playerID string) (string, error) {
	token := RandomID(32)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Sessions[hashToken(token)] = playerID
	if err := fsx.WriteJSON(s.path, s.data); err != nil {
		delete(s.data.Sessions, hashToken(token))
		return "", err
	}
	return token, nil
}

func (s *Sessions) Lookup(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.data.Sessions[hashToken(token)]
	return id, ok
}

func (s *Sessions) Delete(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data.Sessions, hashToken(token))
	return fsx.WriteJSON(s.path, s.data)
}
