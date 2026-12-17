// Package catalogue holds the list of car models the game supports and
// the alias rules that map free text ("Suzuki WagonR") to one canonical key.
package catalogue

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"unicode"
)

//go:embed models.json
var modelsJSON []byte

type Generation struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	YearFrom int    `json:"yearFrom"`
	YearTo   *int   `json:"yearTo"` // nil = still on sale
}

// Contains reports whether year falls in the generation's span.
func (g Generation) Contains(year int) bool {
	return year >= g.YearFrom && (g.YearTo == nil || year <= *g.YearTo)
}

type Model struct {
	Key         string       `json:"key"`
	Make        string       `json:"make"`
	Model       string       `json:"model"`
	Aliases     []string     `json:"aliases"`
	Generations []Generation `json:"generations"`
	// Rarity is a hand-set game tier (common, uncommon, rare, exotic) used
	// for spot points and badges. It is not a market fact.
	Rarity string `json:"rarity"`
}

func (m Model) Name() string { return m.Make + " " + m.Model }

// Generation returns the generation with the given id.
func (m Model) Generation(id string) *Generation {
	for i := range m.Generations {
		if m.Generations[i].ID == id {
			return &m.Generations[i]
		}
	}
	return nil
}

// GenerationForYear returns the generation containing year, but only when
// exactly one does. Overlap years (a changeover year) stay unresolved rather
// than guessed.
func (m Model) GenerationForYear(year int) *Generation {
	var found *Generation
	for i := range m.Generations {
		if m.Generations[i].Contains(year) {
			if found != nil {
				return nil
			}
			found = &m.Generations[i]
		}
	}
	return found
}

type Catalogue struct {
	Models  []Model
	byKey   map[string]*Model
	byAlias map[string]string
}

// Normalise lower-cases text and reduces punctuation to single spaces, so
// "Wagon-R", "wagon  r" and "WAGON R" compare equal.
func Normalise(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// Load parses the embedded model list.
func Load() (*Catalogue, error) {
	var f struct {
		Models []Model `json:"models"`
	}
	if err := json.Unmarshal(modelsJSON, &f); err != nil {
		return nil, err
	}
	c := &Catalogue{Models: f.Models, byKey: map[string]*Model{}, byAlias: map[string]string{}}
	sort.Slice(c.Models, func(i, j int) bool { return c.Models[i].Name() < c.Models[j].Name() })
	for i := range c.Models {
		m := &c.Models[i]
		c.byKey[m.Key] = m
		c.byAlias[Normalise(m.Name())] = m.Key
		for _, a := range m.Aliases {
			c.byAlias[Normalise(a)] = m.Key
		}
	}
	return c, nil
}

func (c *Catalogue) Get(key string) *Model { return c.byKey[key] }

// Resolve maps a free-text "make model" to a canonical key. Matching is
// exact after normalisation: a Vitz is never resolved to a Yaris, and an
// unknown name returns "".
func (c *Catalogue) Resolve(text string) string {
	return c.byAlias[Normalise(text)]
}
