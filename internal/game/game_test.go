package game

import (
	"encoding/json"
	"testing"

	"github.com/sharindanic/lakhspot/internal/store"
)

func s(id, player, model, at, estimate string) store.Sighting {
	return store.Sighting{ID: id, PlayerID: player, RequestID: id, ModelKey: model, CreatedAt: at, Estimate: json.RawMessage(estimate)}
}

const priced = `{"status":"ok","medianLkr":7000000}`
const repriced = `{"status":"ok","medianLkr":9000000}`
const unpriced = `{"status":"insufficient_data","medianLkr":null}`

func TestRepeatScanAddsNoScore(t *testing.T) {
	all := []store.Sighting{
		s("1", "a", "suzuki-wagon-r", "2026-12-01T10:00:00Z", priced),
		s("2", "a", "suzuki-wagon-r", "2026-12-02T10:00:00Z", repriced), // repeat: kept, not scored
		s("3", "a", "toyota-yaris", "2026-12-03T10:00:00Z", unpriced),
		s("4", "b", "suzuki-wagon-r", "2026-12-01T09:00:00Z", priced),
	}
	g := BuildGarage("a", all)
	if g.UniqueModels != 2 || g.SightingCount != 3 || g.PricedEntries != 1 || g.GarageValueLkr != 7_000_000 {
		t.Fatalf("garage: %+v", g)
	}
	if g.Entries[0].Scoring.ID != "1" || len(g.Entries[0].Sightings) != 2 {
		t.Fatalf("first sighting must be the scoring one: %+v", g.Entries[0])
	}
	if g.Entries[1].ValueLkr != nil {
		t.Fatal("unpriced model is collected with no value")
	}
}

func TestLeaderboardTiesAndValueSeparate(t *testing.T) {
	players := []store.Player{{ID: "a", Nickname: "Zed"}, {ID: "b", Nickname: "amal"}, {ID: "c", Nickname: "Cat"}, {ID: "d", Nickname: "Dee"}}
	all := []store.Sighting{
		s("1", "a", "m1", "1", unpriced), s("2", "a", "m2", "2", unpriced),
		s("3", "b", "m1", "1", priced), s("4", "b", "m2", "2", priced),
		s("5", "c", "m1", "1", `{"status":"ok","medianLkr":90000000}`),
	}
	rows := Leaderboard(players, all, "c", nil)
	want := []struct {
		nick string
		rank int
	}{{"amal", 1}, {"Zed", 1}, {"Cat", 3}, {"Dee", 4}}
	for i, w := range want {
		if rows[i].Nickname != w.nick || rows[i].Rank != w.rank {
			t.Fatalf("row %d = %+v, want %v", i, rows[i], w)
		}
	}
	// The richest garage (Cat) does not outrank more models.
	if !rows[2].IsYou || rows[2].GarageValueLkr != 90_000_000 || rows[0].GarageValueLkr != 14_000_000 {
		t.Fatalf("values: %+v", rows)
	}
}

func TestRarityPointsAndBadges(t *testing.T) {
	look := Lookup(func(k string) Info {
		switch k {
		case "bmw":
			return Info{Make: "BMW", Rarity: Exotic}
		case "chr":
			return Info{Make: "Toyota", Rarity: Rare}
		}
		return Info{Make: "Toyota", Rarity: ""}
	})
	all := []store.Sighting{
		s("1", "a", "vitz", "1", priced), s("2", "a", "vitz", "2", priced), s("3", "a", "vitz", "3", priced),
		s("4", "a", "chr", "4", unpriced),
	}
	before := BuildGarage("a", all)
	Decorate(&before, look)
	if before.SpotPoints != 4 || before.Entries[1].Rarity != Rare || before.Entries[0].Rarity != Common {
		t.Fatalf("points/rarity: %+v", before)
	}
	earned := map[string]bool{}
	for _, b := range before.Badges {
		earned[b.ID] = b.Earned
	}
	if !earned["first-spot"] || !earned["rare-find"] || !earned["regular"] || earned["unicorn"] || earned["five-up"] || earned["crore-club"] {
		t.Fatalf("badges: %v", before.Badges)
	}
	all = append(all, s("5", "a", "bmw", "5", `{"status":"ok","medianLkr":20000000}`))
	after := BuildGarage("a", all)
	Decorate(&after, look)
	nb := NewBadges(before, after)
	if after.SpotPoints != 9 || len(nb) != 2 || nb[0].ID != "unicorn" || nb[1].ID != "crore-club" {
		t.Fatalf("after: points %d new %v", after.SpotPoints, nb)
	}
	// Points never change rank: more models still wins.
	rows := Leaderboard([]store.Player{{ID: "a", Nickname: "A"}, {ID: "b", Nickname: "B"}},
		append(all, s("6", "b", "m1", "1", unpriced), s("7", "b", "m2", "1", unpriced), s("8", "b", "m3", "1", unpriced), s("9", "b", "m4", "1", unpriced)), "a", look)
	if rows[0].Nickname != "B" || rows[0].SpotPoints != 4 || rows[1].SpotPoints != 9 {
		t.Fatalf("rows: %+v", rows)
	}
}

func TestUnpricedEntryTakesFirstLaterPrice(t *testing.T) {
	all := []store.Sighting{
		s("1", "a", "toyota-yaris", "1", unpriced),
		s("2", "a", "toyota-yaris", "2", priced),
		s("3", "a", "toyota-yaris", "3", repriced), // a value is never replaced
	}
	g := BuildGarage("a", all)
	e := g.Entries[0]
	if g.UniqueModels != 1 || g.PricedEntries != 1 || g.GarageValueLkr != 7_000_000 || e.Scoring.ID != "1" || e.Valued == nil || e.Valued.ID != "2" {
		t.Fatalf("garage: %+v", g)
	}
}
