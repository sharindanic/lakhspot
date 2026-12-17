// Package vision asks a local Ollama model which catalogue car is in a
// plate-masked photo. The model only ever names a make/model: it is never
// asked for a price, an exact year, a trim, mileage or condition.
package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sharindanic/lakhspot/internal/catalogue"
)

// Recognition statuses.
const (
	StatusIdentified  = "identified"  // one confident catalogue match
	StatusAmbiguous   = "ambiguous"   // candidates need the player's confirmation
	StatusUnknown     = "unknown"     // a car, but no supported model recognised
	StatusNotACar     = "not_a_car"   // rejected: cannot be collected
	StatusUnavailable = "unavailable" // Ollama not reachable or model missing
	StatusFailed      = "failed"      // Ollama answered with something unusable
)

type Candidate struct {
	ModelKey     string  `json:"modelKey"`
	Make         string  `json:"make"`
	Model        string  `json:"model"`
	GenerationID string  `json:"generationId,omitempty"`
	Generation   string  `json:"generation,omitempty"`
	Confidence   float64 `json:"confidence"`
}

type Result struct {
	Status     string      `json:"status"`
	Candidates []Candidate `json:"candidates"`
	Engine     string      `json:"engine"`
	Detail     string      `json:"detail,omitempty"`
}

type Client struct {
	URL   string
	Model string
	HTTP  *http.Client
	cat   *catalogue.Catalogue
}

func New(url, model string, cat *catalogue.Catalogue) *Client {
	return &Client{URL: strings.TrimRight(url, "/"), Model: model, cat: cat, HTTP: &http.Client{Timeout: 3 * time.Minute}}
}

func (c *Client) engine() string { return "ollama:" + c.Model }

func (c *Client) prompt() string {
	var b strings.Builder
	b.WriteString("You identify the main car in a photo for a car-spotting game in Sri Lanka.\n")
	b.WriteString("Licence plates were deliberately covered with black rectangles. Ignore them and never guess plate text.\n")
	b.WriteString("Rules:\n")
	b.WriteString("- If the photo does not clearly show a real car, set isCar to false and return no candidates.\n")
	b.WriteString("- Choose only from the supported list below, using the exact key.\n")
	b.WriteString("- If the car is not on the list, or you cannot tell, set unknown to true and return no candidates. Do not pick the nearest lookalike.\n")
	b.WriteString("- Return at most 3 candidates, most likely first, each with confidence between 0 and 1.\n")
	b.WriteString("- Set generationId only when the body shape clearly matches one generation listed for that model; otherwise null.\n")
	b.WriteString("- Do not state a price, an exact year, a trim level, mileage or condition.\n\nSupported cars (key: name [generations]):\n")
	for _, m := range c.cat.Models {
		fmt.Fprintf(&b, "%s: %s", m.Key, m.Name())
		if len(m.Generations) > 0 {
			var gs []string
			for _, g := range m.Generations {
				to := "now"
				if g.YearTo != nil {
					to = fmt.Sprint(*g.YearTo)
				}
				gs = append(gs, fmt.Sprintf("%s = %s, %d-%s", g.ID, g.Label, g.YearFrom, to))
			}
			fmt.Fprintf(&b, " [%s]", strings.Join(gs, "; "))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (c *Client) schema() map[string]any {
	keys := make([]string, len(c.cat.Models))
	for i, m := range c.cat.Models {
		keys[i] = m.Key
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"isCar":   map[string]any{"type": "boolean"},
			"unknown": map[string]any{"type": "boolean"},
			"candidates": map[string]any{
				"type": "array", "maxItems": 3,
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"modelKey":     map[string]any{"type": "string", "enum": keys},
						"generationId": map[string]any{"type": []string{"string", "null"}},
						"confidence":   map[string]any{"type": "number"},
					},
					"required": []string{"modelKey", "confidence"},
				},
			},
		},
		"required": []string{"isCar", "unknown", "candidates"},
	}
}

// Ping reports whether Ollama answers and has the configured model.
func (c *Client) Ping(ctx context.Context) (ok bool, detail string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", c.URL+"/api/tags", nil)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false, "Ollama is not running on the Mac"
	}
	defer resp.Body.Close()
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tags)
	for _, m := range tags.Models {
		if m.Name == c.Model || strings.TrimSuffix(m.Name, ":latest") == c.Model {
			return true, ""
		}
	}
	return false, "Ollama is running but model " + c.Model + " is not downloaded"
}

// Identify sends one masked still frame to Ollama.
func (c *Client) Identify(ctx context.Context, jpeg []byte) Result {
	body, _ := json.Marshal(map[string]any{
		"model":   c.Model,
		"stream":  false,
		"format":  c.schema(),
		"options": map[string]any{"temperature": 0},
		"messages": []map[string]any{
			{"role": "system", "content": c.prompt()},
			{"role": "user", "content": "Which supported car is this? Answer as JSON.", "images": []string{base64.StdEncoding.EncodeToString(jpeg)}},
		},
	})
	req, _ := http.NewRequestWithContext(ctx, "POST", c.URL+"/api/chat", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Result{Status: StatusUnavailable, Candidates: []Candidate{}, Engine: c.engine(), Detail: "Ollama is not reachable on the Mac."}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		detail := "Ollama returned an error."
		if resp.StatusCode == 404 {
			detail = "Model " + c.Model + " is not downloaded in Ollama."
		}
		return Result{Status: StatusUnavailable, Candidates: []Candidate{}, Engine: c.engine(), Detail: detail}
	}
	var chat struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(raw, &chat) != nil {
		return Result{Status: StatusFailed, Candidates: []Candidate{}, Engine: c.engine(), Detail: "Unreadable answer from the model."}
	}
	r := c.Validate(chat.Message.Content)
	r.Engine = c.engine()
	return r
}

// Validate checks a model answer against the catalogue. Anything that is not
// a supported key is discarded, so invented cars never reach the player.
func (c *Client) Validate(content string) Result {
	var a struct {
		IsCar      *bool `json:"isCar"`
		Unknown    bool  `json:"unknown"`
		Candidates []struct {
			ModelKey     string   `json:"modelKey"`
			GenerationID *string  `json:"generationId"`
			Confidence   *float64 `json:"confidence"`
		} `json:"candidates"`
	}
	out := Result{Candidates: []Candidate{}}
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &a); err != nil || a.IsCar == nil {
		out.Status, out.Detail = StatusFailed, "The model's answer was not in the expected format."
		return out
	}
	if !*a.IsCar {
		out.Status = StatusNotACar
		return out
	}
	seen := map[string]bool{}
	for _, cand := range a.Candidates {
		m := c.cat.Get(cand.ModelKey)
		if m == nil || seen[m.Key] || cand.Confidence == nil {
			continue
		}
		seen[m.Key] = true
		conf := *cand.Confidence
		if conf > 1 && conf <= 100 {
			conf /= 100
		}
		if conf < 0 || conf > 1 || conf != conf {
			continue
		}
		oc := Candidate{ModelKey: m.Key, Make: m.Make, Model: m.Model, Confidence: conf}
		if cand.GenerationID != nil {
			if g := m.Generation(*cand.GenerationID); g != nil {
				oc.GenerationID, oc.Generation = g.ID, g.Label
			}
		}
		out.Candidates = append(out.Candidates, oc)
	}
	sort.SliceStable(out.Candidates, func(i, j int) bool { return out.Candidates[i].Confidence > out.Candidates[j].Confidence })
	if len(out.Candidates) > 3 {
		out.Candidates = out.Candidates[:3]
	}
	switch {
	case a.Unknown || len(out.Candidates) == 0:
		out.Status, out.Candidates = StatusUnknown, []Candidate{}
	case out.Candidates[0].Confidence >= 0.75 && (len(out.Candidates) == 1 || out.Candidates[0].Confidence-out.Candidates[1].Confidence >= 0.25):
		out.Status = StatusIdentified
	default:
		out.Status = StatusAmbiguous
	}
	return out
}
