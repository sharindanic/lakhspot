package pricing

import "testing"

func ip(v int) *int       { return &v }
func sp(v string) *string { return &v }

func obs(id string, year int, cond *string, price int64) Observation {
	return Observation{Source: "T", SourceID: id, ModelKey: "m", Year: ip(year), Condition: cond, PriceLkr: price, ObservedOn: "2026-11-23"}
}

func TestQuantileType7(t *testing.T) {
	v := []int64{10, 20, 30, 40}
	// positions: median h=1.5 -> 25; Q1 h=0.75 -> 17.5 -> 18; Q3 h=2.25 -> 32.5 -> 33
	if got := Quantile(v, 0.5); got != 25 {
		t.Errorf("median = %d", got)
	}
	if got := Quantile(v, 0.25); got != 18 {
		t.Errorf("q1 = %d", got)
	}
	if got := Quantile(v, 0.75); got != 33 {
		t.Errorf("q3 = %d", got)
	}
	if got := Quantile([]int64{7}, 0.25); got != 7 {
		t.Errorf("single = %d", got)
	}
}

func TestExactYearThenFallbacks(t *testing.T) {
	used := sp(CondUsed)
	b := NewBook(File{DataAsOf: "2026-11-23", Observations: []Observation{
		obs("1", 2015, used, 5_000_000), obs("2", 2015, used, 6_000_000), obs("3", 2015, used, 7_000_000),
		obs("4", 2016, used, 8_000_000), obs("5", 2016, used, 9_000_000),
		obs("6", 2019, used, 12_000_000),
	}})
	e := b.Estimate(Query{ModelKey: "m", Year: ip(2015)})
	if e.Status != "ok" || e.Fallback != FallbackNone || *e.MedianLkr != 6_000_000 || e.SampleCount != 3 {
		t.Fatalf("exact year: %+v", e)
	}
	if *e.LowLkr != 5_500_000 || *e.HighLkr != 6_500_000 {
		t.Fatalf("middle 50%%: %d..%d", *e.LowLkr, *e.HighLkr)
	}
	// 2016 has only two ads: widen to the generation 2014-2017 (five ads).
	to := 2017
	e = b.Estimate(Query{ModelKey: "m", Year: ip(2016), GenerationID: "g", GenFrom: 2014, GenTo: &to})
	if e.Status != "ok" || e.Fallback != FallbackGeneration || e.SampleCount != 5 || *e.YearFrom != 2015 || *e.YearTo != 2016 {
		t.Fatalf("generation fallback: %+v", e)
	}
	// No generation known: widen to every year, labelled as such.
	e = b.Estimate(Query{ModelKey: "m", Year: ip(2016)})
	if e.Status != "ok" || e.Fallback != FallbackAllYears || e.SampleCount != 6 {
		t.Fatalf("all-years fallback: %+v", e)
	}
}

func TestSparseAndMissing(t *testing.T) {
	b := NewBook(File{DataAsOf: "2026-11-23", Observations: []Observation{
		obs("1", 2015, nil, 5_000_000), obs("2", 2015, nil, 6_000_000),
	}})
	e := b.Estimate(Query{ModelKey: "m", Year: ip(2015)})
	if e.Status != "insufficient_data" || e.SampleCount != 2 || e.MedianLkr != nil || e.LowLkr != nil {
		t.Fatalf("two ads must be insufficient: %+v", e)
	}
	e = b.Estimate(Query{ModelKey: "toyota-yaris"})
	if e.Status != "insufficient_data" || e.SampleCount != 0 || e.MedianLkr != nil || e.DataAsOf != "2026-11-23" || e.Basis != "asking_price" {
		t.Fatalf("missing model: %+v", e)
	}
}

func TestConditionCohortsStaySeparate(t *testing.T) {
	used, bn := sp(CondUsed), sp(CondBrandNew)
	b := NewBook(File{Observations: []Observation{
		obs("1", 2025, used, 10_000_000), obs("2", 2025, used, 11_000_000), obs("3", 2025, used, 12_000_000),
		obs("4", 2025, bn, 14_000_000), obs("5", 2025, bn, 14_000_000), obs("6", 2025, bn, 14_000_000), obs("7", 2025, bn, 14_000_000),
		obs("8", 2025, nil, 1_000_000),
	}})
	// No condition chosen: the largest cohort is used and named, not a blend.
	e := b.Estimate(Query{ModelKey: "m", Year: ip(2025)})
	if e.Condition != CondBrandNew || e.ConditionAsked || *e.MedianLkr != 14_000_000 || e.SampleCount != 4 {
		t.Fatalf("default cohort: %+v", e)
	}
	if len(e.Cohorts) != 3 {
		t.Fatalf("want 3 cohorts listed, got %+v", e.Cohorts)
	}
	e = b.Estimate(Query{ModelKey: "m", Year: ip(2025), Condition: CondUsed})
	if *e.MedianLkr != 11_000_000 || e.SampleCount != 3 || !e.ConditionAsked {
		t.Fatalf("used cohort: %+v", e)
	}
	// A chosen cohort that is too thin is never swapped for another one.
	e = b.Estimate(Query{ModelKey: "m", Year: ip(2025), Condition: CondUnknown})
	if e.Status != "insufficient_data" || e.SampleCount != 1 || e.Condition != CondUnknown {
		t.Fatalf("thin unknown cohort: %+v", e)
	}
}
