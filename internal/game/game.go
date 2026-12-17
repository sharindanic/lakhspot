// Package game derives garages and the leaderboard from raw sightings.
//
// Scoring rule: one entry per player and canonical make/model. The first
// sighting of a model is the scoring one; later sightings of the same model
// are kept but add no model count, and no garage value either, with one
// exception: a model collected with no price takes its value from the first
// later sighting that has one. Plate text plays
// no part: it is never read, stored or compared.
package game

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/sharindanic/lakhspot/internal/store"
)

type Entry struct {
	ModelKey  string           `json:"modelKey"`
	Scoring   store.Sighting   `json:"scoring"`
	Sightings []store.Sighting `json:"sightings"`
	ValueLkr  *int64           `json:"valueLkr"` // nil when the model had no usable price
	// Valued is the sighting whose saved estimate supplies ValueLkr: the
	// scoring one when it had a price, otherwise the first later sighting of
	// the same model that did. A value, once set, is never replaced.
	Valued *store.Sighting `json:"valued"`
	Rarity string          `json:"rarity"`
	Points int             `json:"points"`
}

type Garage struct {
	PlayerID       string  `json:"playerId"`
	UniqueModels   int     `json:"uniqueModels"`
	PricedEntries  int     `json:"pricedEntries"`
	GarageValueLkr int64   `json:"garageValueLkr"`
	SightingCount  int     `json:"sightingCount"`
	Entries        []Entry `json:"entries"`
	SpotPoints     int     `json:"spotPoints"`
	BadgesEarned   int     `json:"badgesEarned"`
	Badges         []Badge `json:"badges"`
}

func value(s store.Sighting) *int64 {
	var e struct {
		Status    string `json:"status"`
		MedianLkr *int64 `json:"medianLkr"`
	}
	if json.Unmarshal(s.Estimate, &e) != nil || e.Status != "ok" {
		return nil
	}
	return e.MedianLkr
}

func before(a, b store.Sighting) bool {
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt < b.CreatedAt
	}
	return a.ID < b.ID
}

// BuildGarage groups one player's sightings into scoring entries.
func BuildGarage(playerID string, sightings []store.Sighting) Garage {
	g := Garage{PlayerID: playerID, Entries: []Entry{}}
	idx := map[string]int{}
	var mine []store.Sighting
	for _, s := range sightings {
		if s.PlayerID == playerID {
			mine = append(mine, s)
		}
	}
	sort.SliceStable(mine, func(i, j int) bool { return before(mine[i], mine[j]) })
	for _, s := range mine {
		i, ok := idx[s.ModelKey]
		if !ok {
			idx[s.ModelKey] = len(g.Entries)
			e := Entry{ModelKey: s.ModelKey, Scoring: s, Sightings: []store.Sighting{s}, ValueLkr: value(s)}
			if e.ValueLkr != nil {
				v := s
				e.Valued = &v
			}
			g.Entries = append(g.Entries, e)
			continue
		}
		g.Entries[i].Sightings = append(g.Entries[i].Sightings, s)
		if g.Entries[i].ValueLkr == nil {
			if v := value(s); v != nil {
				sv := s
				g.Entries[i].ValueLkr, g.Entries[i].Valued = v, &sv
			}
		}
	}
	g.SightingCount = len(mine)
	g.UniqueModels = len(g.Entries)
	for _, e := range g.Entries {
		if e.ValueLkr != nil {
			g.PricedEntries++
			g.GarageValueLkr += *e.ValueLkr
		}
	}
	return g
}

type Row struct {
	Rank           int    `json:"rank"`
	PlayerID       string `json:"playerId"`
	Nickname       string `json:"nickname"`
	UniqueModels   int    `json:"uniqueModels"`
	PricedEntries  int    `json:"pricedEntries"`
	GarageValueLkr int64  `json:"garageValueLkr"`
	SpotPoints     int    `json:"spotPoints"`
	BadgesEarned   int    `json:"badgesEarned"`
	IsYou          bool   `json:"isYou"`
}

// Leaderboard ranks by unique model count only. Spot points and badges are
// shown alongside and never affect rank.
// Equal counts share a rank
// ("1, 1, 3"). Garage value is reported alongside and never affects rank.
func Leaderboard(players []store.Player, sightings []store.Sighting, you string, look Lookup) []Row {
	rows := make([]Row, 0, len(players))
	for _, p := range players {
		g := BuildGarage(p.ID, sightings)
		Decorate(&g, look)
		rows = append(rows, Row{PlayerID: p.ID, Nickname: p.Nickname, UniqueModels: g.UniqueModels,
			PricedEntries: g.PricedEntries, GarageValueLkr: g.GarageValueLkr,
			SpotPoints: g.SpotPoints, BadgesEarned: g.BadgesEarned, IsYou: p.ID == you})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].UniqueModels != rows[j].UniqueModels {
			return rows[i].UniqueModels > rows[j].UniqueModels
		}
		return strings.ToLower(rows[i].Nickname) < strings.ToLower(rows[j].Nickname)
	})
	for i := range rows {
		rows[i].Rank = i + 1
		if i > 0 && rows[i].UniqueModels == rows[i-1].UniqueModels {
			rows[i].Rank = rows[i-1].Rank
		}
	}
	return rows
}
