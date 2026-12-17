// Command import builds the local price catalogue from a dated snapshot and
// an optional dealer CSV. Run it once, and again only to refresh on purpose.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/sharindanic/lakhspot/internal/catalogue"
	"github.com/sharindanic/lakhspot/internal/fsx"
	"github.com/sharindanic/lakhspot/internal/importer"
)

const (
	snapshotURL  = "https://seyone.dev/data/sl-used-cars-2026-11-23.json"
	snapshotName = "sl-used-cars-2026-11-23.json"
	attribution  = "Sri Lanka used-car listings snapshot by seyone.dev (https://seyone.dev/blog/sri-lanka-used-car-prices-2026)"
)

var focus = []string{"toyota-yaris", "toyota-aqua", "toyota-prius", "suzuki-wagon-r", "honda-fit"}

func main() {
	dataDir := flag.String("data", envOr("LAKHSPOT_DATA", "data"), "data directory")
	snap := flag.String("snapshot", "", "path to the JSON snapshot (default <data>/raw/"+snapshotName+")")
	csvPath := flag.String("csv", "", "optional dealer CSV to import as a second input")
	fetch := flag.Bool("fetch", false, "download the snapshot into <data>/raw first (needs internet, once)")
	flag.Parse()

	if *snap == "" {
		*snap = filepath.Join(*dataDir, "raw", snapshotName)
	}
	if *fetch {
		if err := download(snapshotURL, *snap); err != nil {
			fail("download: %v", err)
		}
		fmt.Printf("Downloaded %s\n", *snap)
	}
	cat, err := catalogue.Load()
	if err != nil {
		fail("catalogue: %v", err)
	}
	im := importer.New(cat)
	f, err := os.Open(*snap)
	if err != nil {
		fail("cannot open snapshot %s: %v\nRun with -fetch once, or pass -snapshot /path/to/file.json", *snap, err)
	}
	if err := im.AddSnapshot(f, filepath.Base(*snap), attribution); err != nil {
		fail("%v", err)
	}
	f.Close()
	if *csvPath != "" {
		c, err := os.Open(*csvPath)
		if err != nil {
			fail("cannot open csv: %v", err)
		}
		if err := im.AddDealerCSV(c, filepath.Base(*csvPath)); err != nil {
			fail("%v", err)
		}
		c.Close()
	}
	out := im.Finish(time.Now())
	dest := filepath.Join(*dataDir, "catalogue", "observations.json")
	if err := fsx.WriteJSON(dest, out); err != nil {
		fail("write: %v", err)
	}

	r := im.Report
	fmt.Printf("\nData date %s. Read %d records, kept %d usable asking prices.\n", out.DataAsOf, r.Records, r.Usable)
	fmt.Printf("\n%-24s %7s %7s\n", "MODEL", "FOUND", "USABLE")
	row := func(key string) {
		name, found, usable := cat.Get(key).Name(), 0, 0
		if mc := r.Models[key]; mc != nil {
			found, usable = mc.Found, mc.Usable
		}
		note := ""
		if usable == 0 {
			note = "  -> app shows \"Price unavailable\""
		}
		fmt.Printf("%-24s %7d %7d%s\n", name, found, usable, note)
	}
	isFocus := map[string]bool{}
	for _, k := range focus {
		isFocus[k] = true
		row(k)
	}
	var rest []string
	for k := range r.Models {
		if !isFocus[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	if len(rest) > 0 {
		fmt.Println("-- other models in the data --")
	}
	for _, k := range rest {
		row(k)
	}
	fmt.Println("\nDropped records:")
	var reasons []string
	for k := range r.Drops {
		reasons = append(reasons, k)
	}
	sort.Strings(reasons)
	for _, k := range reasons {
		fmt.Printf("  %5d  %s\n", r.Drops[k], k)
	}
	for name, n := range r.Unmapped {
		fmt.Printf("  unmapped model name %q: %d\n", name, n)
	}
	fmt.Printf("\nWrote %s\n", dest)
}

func download(url, dest string) error {
	c := &http.Client{Timeout: 2 * time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	return fsx.WriteFile(dest, raw, 0o600)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "import: "+format+"\n", a...)
	os.Exit(1)
}
