package game

import "fmt"

// Rarity tiers are hand-set game labels in the catalogue (models.json), not
// market facts. Spot points and badges are extras shown beside the score:
// rank is still decided by unique model count alone.
const (
	Common   = "common"
	Uncommon = "uncommon"
	Rare     = "rare"
	Exotic   = "exotic"
)

// Points is what one collected model of each tier is worth.
func Points(rarity string) int {
	switch rarity {
	case Uncommon:
		return 2
	case Rare:
		return 3
	case Exotic:
		return 5
	}
	return 1
}

// Info is what the game needs to know about a model.
type Info struct{ Make, Rarity string }

// Lookup returns the info for a model key. A nil Lookup, or an unknown key,
// means a common car of no particular make.
type Lookup func(modelKey string) Info

func (l Lookup) get(key string) Info {
	if l == nil {
		return Info{Rarity: Common}
	}
	i := l(key)
	if i.Rarity == "" {
		i.Rarity = Common
	}
	return i
}

type Badge struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	How    string `json:"how"`
	Earned bool   `json:"earned"`
	Have   int64  `json:"have"`
	Need   int64  `json:"need"`
	Unit   string `json:"unit"` // "" for a plain count, "lakh" for value
}

const lakh = 100_000

// Decorate fills in rarity, spot points and badges on a built garage.
func Decorate(g *Garage, look Lookup) {
	var models, rarePlus, exotic, bestMake, bestRepeat int64
	makes := map[string]int64{}
	g.SpotPoints = 0
	for i := range g.Entries {
		e := &g.Entries[i]
		in := look.get(e.ModelKey)
		e.Rarity = in.Rarity
		e.Points = Points(in.Rarity)
		g.SpotPoints += e.Points
		models++
		if in.Rarity == Rare || in.Rarity == Exotic {
			rarePlus++
		}
		if in.Rarity == Exotic {
			exotic++
		}
		if in.Make != "" {
			makes[in.Make]++
			bestMake = max(bestMake, makes[in.Make])
		}
		bestRepeat = max(bestRepeat, int64(len(e.Sightings)))
	}
	valueLakh := g.GarageValueLkr / lakh
	add := func(id, name, how string, have, need int64, unit string) {
		g.Badges = append(g.Badges, Badge{ID: id, Name: name, How: how, Earned: have >= need, Have: min(have, need), Need: need, Unit: unit})
	}
	g.Badges = []Badge{}
	add("first-spot", "First Spot", "Collect your first model", models, 1, "")
	add("five-up", "Five Up", "Collect 5 different models", models, 5, "")
	add("ten-up", "Ten Up", "Collect 10 different models", models, 10, "")
	add("quarter", "Quarter Century", "Collect 25 different models", models, 25, "")
	add("rare-find", "Rare Find", "Collect a rare or exotic model", rarePlus, 1, "")
	add("rare-hunter", "Rare Hunter", "Collect 5 rare or exotic models", rarePlus, 5, "")
	add("unicorn", "Unicorn", "Collect an exotic model", exotic, 1, "")
	add("brand-loyal", "Brand Loyal", "Collect 5 models from one make", bestMake, 5, "")
	add("regular", "Regular", "Spot the same model 3 times", bestRepeat, 3, "")
	add("crore-club", "Crore Club", "Garage asking value of Rs 1 crore", valueLakh, 100, "lakh")
	add("ten-crore", "Ten Crore Club", "Garage asking value of Rs 10 crore", valueLakh, 1000, "lakh")
	g.BadgesEarned = 0
	for _, b := range g.Badges {
		if b.Earned {
			g.BadgesEarned++
		}
	}
}

// NewBadges lists badges earned in after that were not earned in before.
func NewBadges(before, after Garage) []Badge {
	had := map[string]bool{}
	for _, b := range before.Badges {
		had[b.ID] = b.Earned
	}
	out := []Badge{}
	for _, b := range after.Badges {
		if b.Earned && !had[b.ID] {
			out = append(out, b)
		}
	}
	return out
}

func (b Badge) String() string { return fmt.Sprintf("%s %d/%d", b.ID, b.Have, b.Need) }
