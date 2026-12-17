package importer

import (
	"strings"
	"testing"
	"time"

	"github.com/sharindanic/lakhspot/internal/catalogue"
)

const fixture = `{
 "metadata": {"collectionDate": "2026-11-23"},
 "modelSummary": {"Suzuki Alto": {"count": 999}},
 "listings": [
  {"id":"a1","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto 2015","priceLkr":4000000,"priceStatus":"priced","modelYear":2015,"mileageKm":50000,"condition":"Used"},
  {"id":"a2","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto 2015","priceLkr":4200000,"priceStatus":"priced","modelYear":2015,"mileageKm":null,"condition":null},
  {"id":"a3","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto 2016 negotiable","priceLkr":4400000,"priceStatus":"priced","isNegotiable":true,"modelYear":2016,"mileageKm":0,"condition":"Brand New"},
  {"id":"a3","platform":"Ikman","model":"Suzuki Alto","title":"dup","priceLkr":4400000,"priceStatus":"priced","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"a3","platform":"CarMarket","model":"Suzuki Alto","title":"same id, other source","priceLkr":4300000,"priceStatus":"priced","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"a4","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto","priceLkr":null,"priceStatus":"negotiable","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"a5","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto","priceLkr":43,"priceStatus":"dummy_price","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"a6","platform":"HitAd","model":"Suzuki Alto","title":"<a href=\"x\" title=\"y\"> Alto Cars for Rent","priceLkr":700000,"priceStatus":"priced","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"a7","platform":"Ikman","model":"Suzuki Alto","title":"Alto down payment only","priceLkr":900000,"priceStatus":"priced","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"a8","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto 2017","priceLkr":54900000,"priceStatus":"priced","modelYear":2017,"mileageKm":0,"condition":null},
  {"id":"a9","platform":"Ikman","model":"Suzuki Alto","title":"Suzuki Alto","priceLkr":75000,"priceStatus":"priced","modelYear":2016,"mileageKm":0,"condition":null},
  {"id":"v1","platform":"Ikman","model":"Toyota Vitz","title":"Toyota Vitz 2018","priceLkr":9000000,"priceStatus":"priced","modelYear":2018,"mileageKm":0,"condition":null},
  {"id":"z1","platform":"Ikman","model":"Bajaj RE","title":"three wheeler","priceLkr":1500000,"priceStatus":"priced","modelYear":2018,"mileageKm":0,"condition":null}
 ]}`

func TestSnapshotRules(t *testing.T) {
	cat, _ := catalogue.Load()
	im := New(cat)
	if err := im.AddSnapshot(strings.NewReader(fixture), "fixture.json", ""); err != nil {
		t.Fatal(err)
	}
	f := im.Finish(time.Now())
	if f.DataAsOf != "2026-11-23" {
		t.Errorf("dataAsOf = %q", f.DataAsOf)
	}
	alto := im.Report.Models["suzuki-alto"]
	if alto.Found != 11 || alto.Usable != 4 {
		t.Errorf("alto found/usable = %d/%d, want 11/4", alto.Found, alto.Usable)
	}
	want := map[string]int{DropDuplicate: 1, DropNoPrice: 1, DropFlagged: 1, DropNotSale: 1, DropInstalment: 1, DropOutOfRange: 2, DropUnmapped: 1}
	for k, v := range want {
		if im.Report.Drops[k] != v {
			t.Errorf("drops[%q] = %d, want %d", k, im.Report.Drops[k], v)
		}
	}
	// A Vitz is imported as a Vitz and never becomes Yaris data.
	if im.Report.Models["toyota-yaris"] != nil {
		t.Error("Yaris must have no observations")
	}
	for _, o := range f.Observations {
		if o.ModelKey == "toyota-yaris" {
			t.Error("found a Yaris observation")
		}
		if o.SourceID == "a2" && o.Condition != nil {
			t.Error("unknown condition must stay null")
		}
		if o.SourceID == "a3" && o.Source == "Ikman" && (o.Condition == nil || *o.Condition != "brand_new") {
			t.Error("negotiable full price must be kept with its condition")
		}
	}
}

func TestDealerCSV(t *testing.T) {
	cat, _ := catalogue.Load()
	im := New(cat)
	csv := "make,model,year,trim,condition,price_lkr,observed_date,source,source_id\n" +
		"Toyota,Yaris,2021,G,Used,\"11,500,000\",2026-12-01,Dealer A,d1\n" +
		"Toyota,Yaris,2021,G,Used,11900000,2026-12-01,Dealer A,d2\n" +
		"Toyota,Yaris,2021,G,Used,0,2026-12-01,Dealer A,d3\n" +
		"Toyota,Yaris,2021,G,Used,12000000,not-a-date,Dealer A,d4\n"
	if err := im.AddDealerCSV(strings.NewReader(csv), "dealer.csv"); err != nil {
		t.Fatal(err)
	}
	f := im.Finish(time.Now())
	if len(f.Observations) != 2 || f.DataAsOf != "2026-12-01" || *f.Observations[0].Trim != "G" || f.Observations[0].PriceLkr != 11_500_000 {
		t.Fatalf("csv import: %+v", f)
	}
	if err := New(cat).AddDealerCSV(strings.NewReader("make,model\nA,B\n"), "bad.csv"); err == nil {
		t.Error("missing columns must be an error")
	}
}
