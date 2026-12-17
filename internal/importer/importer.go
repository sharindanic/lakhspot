// Package importer normalises price inputs (the dated JSON snapshot and an
// optional dealer CSV) into observations. It runs only when the import
// command is invoked; scanning never touches a marketplace.
package importer

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sharindanic/lakhspot/internal/catalogue"
	"github.com/sharindanic/lakhspot/internal/pricing"
)

// Drop reasons, as printed in the import report.
const (
	DropDuplicate  = "duplicate source+id"
	DropUnmapped   = "model not in catalogue"
	DropNoPrice    = "missing or non-positive price"
	DropFlagged    = "flagged by source as typo, bait or dummy price"
	DropNotSale    = "rental, parts or wanted ad"
	DropInstalment = "instalment, deposit or down-payment price"
	DropOutOfRange = "price implausible for the model (obvious bait or typo)"
	DropBadRow     = "unreadable row"
)

// PriceFloorLkr: no roadworthy car in these sources is advertised below
// this, so a lower figure is a deposit, a rental rate or a dummy value.
const PriceFloorLkr = 300_000

// OutlierFactor: after the other filters, an ad more than this many times
// above or below its model's median is treated as a typo (extra or missing
// zero) or bait. Deliberately loose so real old/new spread survives.
const OutlierFactor = 5

var (
	reNotSale    = regexp.MustCompile(`(?i)\b(for rent|rent a|rent|rental|for hire|wanted|spare parts?|for parts)\b`)
	reInstalment = regexp.MustCompile(`(?i)\b(instal?l?ments?|down ?payments?|deposit|monthly|per month|per day)\b`)
	reTag        = regexp.MustCompile(`<[^>]*>`)
)

type ModelCount struct {
	ModelKey string
	Name     string
	Found    int
	Usable   int
}

type Report struct {
	Records  int
	Usable   int
	Drops    map[string]int
	Models   map[string]*ModelCount
	Unmapped map[string]int
}

func newReport() *Report {
	return &Report{Drops: map[string]int{}, Models: map[string]*ModelCount{}, Unmapped: map[string]int{}}
}

type candidate struct {
	obs   pricing.Observation
	title string
}

type Importer struct {
	cat    *catalogue.Catalogue
	seen   map[string]bool
	cands  []candidate
	Report *Report
	Inputs []pricing.Input
	asOf   string
}

func New(cat *catalogue.Catalogue) *Importer {
	return &Importer{cat: cat, seen: map[string]bool{}, Report: newReport()}
}

func (im *Importer) model(key string) *ModelCount {
	mc := im.Report.Models[key]
	if mc == nil {
		mc = &ModelCount{ModelKey: key, Name: im.cat.Get(key).Name()}
		im.Report.Models[key] = mc
	}
	return mc
}

// cleanTitle recovers the ad title when a source row still carries markup.
func cleanTitle(s string) string {
	if strings.Contains(s, "<") {
		if i := strings.LastIndex(s, ">"); i >= 0 {
			s = s[i+1:]
		}
		s = reTag.ReplaceAllString(s, " ")
	}
	return strings.TrimSpace(s)
}

// add applies the per-record rules shared by both input kinds.
func (im *Importer) add(o pricing.Observation, modelText, title, sourceFlag string, dataYear int) bool {
	im.Report.Records++
	drop := func(reason string) bool { im.Report.Drops[reason]++; return false }

	key := im.cat.Resolve(modelText)
	if key == "" {
		im.Report.Unmapped[strings.TrimSpace(modelText)]++
		return drop(DropUnmapped)
	}
	im.model(key).Found++
	id := o.Source + "\x00" + o.SourceID
	if o.SourceID == "" || im.seen[id] {
		return drop(DropDuplicate)
	}
	im.seen[id] = true
	if o.PriceLkr <= 0 {
		return drop(DropNoPrice)
	}
	if sourceFlag == "typo_or_bait" || sourceFlag == "dummy_price" {
		return drop(DropFlagged)
	}
	title = cleanTitle(title)
	if reNotSale.MatchString(title) {
		return drop(DropNotSale)
	}
	if reInstalment.MatchString(title) {
		return drop(DropInstalment)
	}
	if o.PriceLkr < PriceFloorLkr {
		return drop(DropOutOfRange)
	}
	if o.Year != nil && (*o.Year < 1950 || *o.Year > dataYear+1) {
		o.Year = nil
	}
	if o.MileageKm != nil && *o.MileageKm < 0 {
		o.MileageKm = nil
	}
	o.ModelKey = key
	im.cands = append(im.cands, candidate{o, title})
	return true
}

func normCondition(s string) *string {
	var c string
	switch catalogue.Normalise(s) {
	case "used", "registered", "registered used":
		c = pricing.CondUsed
	case "brand new", "new":
		c = pricing.CondBrandNew
	case "unregistered new", "unregistered":
		c = pricing.CondUnregistered
	case "reconditioned", "recondition", "recon":
		c = pricing.CondReconditioned
	default:
		// Includes the snapshot's "Import": it does not say whether the car
		// is new or reconditioned, so it stays in the "not stated" cohort.
		return nil
	}
	return &c
}

type snapshot struct {
	Metadata struct {
		CollectionDate string `json:"collectionDate"`
	} `json:"metadata"`
	Listings []struct {
		ID          string   `json:"id"`
		Platform    string   `json:"platform"`
		Model       string   `json:"model"`
		Title       string   `json:"title"`
		PriceLkr    *float64 `json:"priceLkr"`
		PriceStatus string   `json:"priceStatus"`
		ModelYear   *int     `json:"modelYear"`
		MileageKm   *float64 `json:"mileageKm"`
		Condition   *string  `json:"condition"`
	} `json:"listings"`
}

// AddSnapshot reads the dated JSON snapshot. Only the top-level listings
// array is read; the file's summary tables are ignored so no ad is counted
// twice.
func (im *Importer) AddSnapshot(r io.Reader, name, attribution string) error {
	var s snapshot
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return fmt.Errorf("snapshot %s: %w", name, err)
	}
	date := s.Metadata.CollectionDate
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return fmt.Errorf("snapshot %s: metadata.collectionDate %q is not a date", name, date)
	}
	usable := 0
	for _, l := range s.Listings {
		o := pricing.Observation{Source: l.Platform, SourceID: l.ID, Year: l.ModelYear, ObservedOn: date}
		if l.PriceLkr != nil {
			o.PriceLkr = int64(*l.PriceLkr)
		}
		if l.MileageKm != nil {
			v := int(*l.MileageKm)
			o.MileageKm = &v
		}
		if l.Condition != nil {
			o.Condition = normCondition(*l.Condition)
		}
		if im.add(o, l.Model, l.Title, l.PriceStatus, d.Year()) {
			usable++
		}
	}
	im.note(pricing.Input{Kind: "snapshot", Name: name, Attribution: attribution, DataDate: date, Records: len(s.Listings), Usable: usable})
	return nil
}

// AddDealerCSV reads a small local CSV with the header
// make,model,year,trim,condition,price_lkr,observed_date,source,source_id.
func (im *Importer) AddDealerCSV(r io.Reader, name string) error {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return fmt.Errorf("csv %s: %w", name, err)
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\xef\xbb\xbf")))] = i
	}
	for _, need := range []string{"make", "model", "price_lkr", "observed_date", "source", "source_id"} {
		if _, ok := col[need]; !ok {
			return fmt.Errorf("csv %s: missing column %q", name, need)
		}
	}
	records, usable, latest := 0, 0, ""
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		records++
		get := func(k string) string {
			if i, ok := col[k]; ok && err == nil && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		d, derr := time.Parse("2006-01-02", get("observed_date"))
		if err != nil || derr != nil {
			im.Report.Records++
			im.Report.Drops[DropBadRow]++
			continue
		}
		o := pricing.Observation{Source: get("source"), SourceID: get("source_id"), ObservedOn: get("observed_date")}
		o.PriceLkr, _ = strconv.ParseInt(strings.ReplaceAll(get("price_lkr"), ",", ""), 10, 64)
		if y, e := strconv.Atoi(get("year")); e == nil {
			o.Year = &y
		}
		if t := get("trim"); t != "" {
			o.Trim = &t
		}
		o.Condition = normCondition(get("condition"))
		if im.add(o, get("make")+" "+get("model"), "", "", d.Year()) {
			usable++
			if o.ObservedOn > latest {
				latest = o.ObservedOn
			}
		}
	}
	im.note(pricing.Input{Kind: "dealer_csv", Name: name, DataDate: latest, Records: records, Usable: usable})
	return nil
}

func (im *Importer) note(in pricing.Input) {
	im.Inputs = append(im.Inputs, in)
	if in.DataDate > im.asOf {
		im.asOf = in.DataDate
	}
}

// Finish applies the per-model outlier rule and returns the catalogue file.
func (im *Importer) Finish(now time.Time) pricing.File {
	byModel := map[string][]int64{}
	for _, c := range im.cands {
		byModel[c.obs.ModelKey] = append(byModel[c.obs.ModelKey], c.obs.PriceLkr)
	}
	median := map[string]int64{}
	for k, p := range byModel {
		sort.Slice(p, func(i, j int) bool { return p[i] < p[j] })
		median[k] = pricing.Quantile(p, 0.5)
	}
	out := make([]pricing.Observation, 0, len(im.cands))
	for _, c := range im.cands {
		m := median[c.obs.ModelKey]
		if len(byModel[c.obs.ModelKey]) >= pricing.MinSample && (c.obs.PriceLkr > m*OutlierFactor || c.obs.PriceLkr*OutlierFactor < m) {
			im.Report.Drops[DropOutOfRange]++
			continue
		}
		im.model(c.obs.ModelKey).Usable++
		out = append(out, c.obs)
	}
	im.Report.Usable = len(out)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].SourceID < out[j].SourceID
	})
	return pricing.File{SchemaVersion: 1, DataAsOf: im.asOf, ImportedAt: now.UTC().Format(time.RFC3339), Inputs: im.Inputs, Observations: out}
}
