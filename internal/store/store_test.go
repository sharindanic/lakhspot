package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestFreshFileShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "garage.json")
	if _, err := OpenFile(path); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	var got map[string]any
	json.Unmarshal(raw, &got)
	if got["schemaVersion"].(float64) != 1 || len(got["players"].([]any)) != 0 || len(got["sightings"].([]any)) != 0 || len(got) != 3 {
		t.Fatalf("fresh store = %s", raw)
	}
}

// Many simultaneous saves, each retried, must end as exactly one sighting
// per request, and must all be on disk after a restart.
func TestConcurrentSavesAndRetries(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "garage.json")
	fs, _ := OpenFile(path)
	const players, perPlayer = 4, 25
	var wg sync.WaitGroup
	for p := 0; p < players; p++ {
		pid := fmt.Sprintf("p%d", p)
		if _, err := fs.EnsurePlayer(ctx, pid, "n"); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < perPlayer; i++ {
			for retry := 0; retry < 3; retry++ {
				wg.Add(1)
				go func(pid string, i, retry int) {
					defer wg.Done()
					s := Sighting{ID: fmt.Sprintf("%s-%d-%d", pid, i, retry), PlayerID: pid, RequestID: fmt.Sprint(i), ModelKey: "m", Estimate: json.RawMessage(`{}`)}
					if _, _, err := fs.AddSighting(ctx, s); err != nil {
						t.Error(err)
					}
				}(pid, i, retry)
			}
		}
	}
	wg.Wait()
	reopened, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ps, ss, _ := reopened.Snapshot(ctx)
	if len(ps) != players || len(ss) != players*perPlayer {
		t.Fatalf("after restart: %d players, %d sightings; want %d, %d", len(ps), len(ss), players, players*perPlayer)
	}
	seen := map[string]bool{}
	for _, s := range ss {
		k := s.PlayerID + "/" + s.RequestID
		if seen[k] {
			t.Fatalf("duplicate award for %s", k)
		}
		seen[k] = true
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	s, _ := OpenSessions(path)
	tok, err := s.Create("player-1")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) == "" || contains(string(raw), tok) {
		t.Fatal("the raw token must not be written to disk")
	}
	s2, _ := OpenSessions(path)
	if id, ok := s2.Lookup(tok); !ok || id != "player-1" {
		t.Fatal("session lost across restart")
	}
	if _, ok := s2.Lookup("forged"); ok {
		t.Fatal("forged token accepted")
	}
}

func contains(h, n string) bool {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return true
		}
	}
	return false
}
