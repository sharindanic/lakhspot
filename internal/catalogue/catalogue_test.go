package catalogue

import "testing"

func TestResolve(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"Suzuki Wagon R":   "suzuki-wagon-r",
		"suzuki  WAGON-R":  "suzuki-wagon-r",
		"Suzuki WagonR":    "suzuki-wagon-r",
		"Toyota Yaris":     "toyota-yaris",
		"Toyota Vitz":      "toyota-vitz", // must stay a different model from Yaris
		"Toyota Aqua":      "toyota-aqua",
		"Honda Fit":        "honda-fit",
		"Toyota Prius":     "toyota-prius",
		"Yaris":            "", // a bare model name without a make is not guessed
		"Toyota Spaceship": "",
	}
	for in, want := range cases {
		if got := c.Resolve(in); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", in, got, want)
		}
	}
	if c.Resolve("Toyota Vitz") == c.Resolve("Toyota Yaris") {
		t.Fatal("Vitz and Yaris must not share a key")
	}
}

func TestGenerationForYear(t *testing.T) {
	c, _ := Load()
	aqua := c.Get("toyota-aqua")
	if g := aqua.GenerationForYear(2015); g == nil || g.ID != "gen1" {
		t.Errorf("2015 Aqua should be gen1, got %v", g)
	}
	if g := aqua.GenerationForYear(2021); g != nil {
		t.Errorf("2021 is a changeover year and must stay unresolved, got %v", g.ID)
	}
	if g := aqua.GenerationForYear(1990); g != nil {
		t.Errorf("1990 should match no generation")
	}
}
