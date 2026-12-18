# LakhSpot: Sri Lanka car price finder and car spotting game

Find Sri Lankan car prices by model. Point your phone at a car, the app recognises the
make and model, and shows what that model is **advertised for in Sri Lanka (LKR, in lakh)**.
Then add it to your garage. Friends on the same
Wi-Fi join with a QR code and compete on a leaderboard.

- Runs on your Mac. Phones open it in Safari: nothing to install, no sticker on any car.
- Number plates are blacked out **on the phone** before a photo is sent anywhere.
- Car recognition is a local Ollama model on the Mac. No cloud AI, no analytics, no paid API.
- Prices come from a dated local snapshot of Sri Lankan classified ads. They are
  **asking prices, never sale prices**, and the AI model never produces a price.

## Shortest path: Terminal to scanning a car

First time only (needs internet):

```sh
cd ~/development/lakhspot
brew install go mkcert ollama          # skip the ones you have
ollama serve &                         # or open the Ollama app
ollama pull gemma3:4b                  # about 3.3 GB, one time
make setup                             # packages, plate model, HTTPS certificate (asks for your Mac password once)
make import ARGS=-fetch                # downloads the price snapshot and builds the local catalogue
```

Every time:

```sh
cd ~/development/lakhspot
make run
```

Then:

1. On the Mac open **https://localhost:8443**. It shows a QR code.
2. First time on an iPhone: open the **"First time on a phone"** address the server prints
   (for example `http://192.168.1.20:8080`) in Safari and follow its 4 steps to trust the Mac.
3. Scan the QR with the iPhone camera. Tap **Open camera**, frame the car, **Capture**,
   check the black box covers the plate, tick the box, **Send masked photo**.
4. Read the price card, **Save to garage**.

Stop with **Ctrl+C** in the Terminal running `make run`. Stop Ollama with `pkill ollama`
(or quit the Ollama app).

## What each step does

| Command | What it does |
| --- | --- |
| `npm --prefix web install` | Frontend packages (Svelte, Vite, ONNX Runtime Web). |
| `./scripts/fetch-models.sh` | Downloads the plate detector (7.8 MB) and checks its SHA-256. |
| `./scripts/setup-certs.sh` | Makes an HTTPS certificate for this Mac's current IP and hostname with mkcert. Run it again if the Mac's IP changes. |
| `./bin/lakhspot-import -fetch` | Downloads the snapshot to `data/raw/`, then builds `data/catalogue/observations.json`. |
| `./bin/lakhspot-import` | Re-imports from the file already on disk (works offline). |
| `./bin/lakhspot-import -snapshot /path/file.json -csv dealer.csv` | Import from any path, plus an optional dealer CSV. |
| `make run` | Builds the frontend and the Go server, then serves both on port 8443. |
| `make test` | Go tests and frontend unit tests. |

After the first setup the scanner works with no internet: the browser runtime, the plate
model and the price catalogue are all served from the Mac. (Supabase login, if you turn it
on, does need internet.)

### iPhone trust steps (once per phone)

The camera only works on a trusted HTTPS page. `setup-certs.sh` creates a private
certificate authority on your Mac; the phone has to trust it once:

1. On the phone, open the setup address from the server output in **Safari**.
2. Tap **Download certificate**, then **Allow**.
3. **Settings → Profile Downloaded → Install.**
4. **Settings → General → About → Certificate Trust Settings →** switch on the mkcert certificate.

Only the CA's public certificate is offered to phones. The CA private key stays in
mkcert's folder on the Mac, and the Ollama endpoint is never exposed to the network.

## Login and database (Supabase, optional)

Out of the box there is **no login**: each browser gets an anonymous player (a server-issued
cookie) and everything is stored in local JSON files.

To use free Supabase accounts and keep the garage in Supabase Postgres instead:

1. Create a Supabase project (free plan).
2. In **SQL Editor**, paste and run [`supabase/schema.sql`](supabase/schema.sql).
3. Copy `.env.example` to `.env` and fill `SUPABASE_URL`, `SUPABASE_ANON_KEY`
   (the "publishable"/anon key) and `SUPABASE_SECRET_KEY` (the "secret"/service_role key).
4. `make run`. Players now sign up with email + password (no confirmation email needed).

The keys stay in `.env` on the Mac. Phones only ever talk to the Mac; the Go server talks
to Supabase. Photos stay on the Mac in both modes.

## Price data

**Source.** A dated snapshot of Sri Lankan used-car listings published by seyone.dev:
<https://seyone.dev/data/sl-used-cars-2026-11-23.json>, described at
<https://seyone.dev/blog/sri-lanka-used-car-prices-2026>. Collected 23 Nov 2026 from Ikman,
CarMarket and HitAd. The author's page states no licence or reuse terms, so **the data is not
redistributed in this repository**: it is downloaded to `data/` (git-ignored) on your Mac.
Ask the author before sharing it further.

**What is in it.** 1,853 listings, but only four models: Toyota Raize, Honda Vezel, Suzuki
Alto, Suzuki Wagon R. Result of the import run on that file:

| Model | Found | Usable |
| --- | ---: | ---: |
| Toyota Yaris | 0 | 0 |
| Toyota Aqua | 0 | 0 |
| Toyota Prius | 0 | 0 |
| Suzuki Wagon R | 380 | 322 |
| Honda Fit | 0 | 0 |
| Honda Vezel | 525 | 382 |
| Suzuki Alto | 414 | 356 |
| Toyota Raize | 534 | 374 |

So with the snapshot alone, a Yaris, Aqua, Prius or Fit can be recognised and collected, and
shows **"Price unavailable"**. A Vitz price, another generation or another country's price is
never shown in its place. To price more models, add a dealer CSV or the extra-ads file below.

With the owner's local extra-ads file (ikman.lk, 17 Dec 2026) the same import reads 3,513
records and keeps 3,056: Yaris 50/50, Aqua 52/49, Prius 52/50, Fit 50/50, Wagon R 380/322.
46 of the 48 catalogue models then have a price; Mercedes-Benz C-Class and Toyota KDH/Hiace
still show "Price unavailable" (no matching ikman model page), and BMW 3 Series has only 2 ads
("Insufficient price data").

**Import rules** (`internal/importer`):

- Only the top-level `listings` array is read; the summary tables are ignored.
- Deduplicated by source + listing id.
- Dropped: missing or non-positive price (this is what the source's `negotiable` status means:
  no figure given), ads the source flags as typo/bait/dummy, rentals, parts and wanted ads,
  instalment/deposit/down-payment prices, anything under Rs 300,000, and any price more than
  5× above or below that model's median (an extra or missing zero).
- A full asking price marked negotiable is kept.
- Condition cohorts are kept apart: registered used, brand new, unregistered/new,
  reconditioned, and "not stated" (most ads). The source's "Import" label does not say new or
  reconditioned, so it counts as "not stated".

**Estimate rules** (`internal/pricing`):

- Median, and the middle 50% (25th to 75th percentile), of comparable asking prices.
- One quantile method everywhere: linear interpolation, Hyndman & Fan type 7 (same as
  Excel `PERCENTILE.INC` and NumPy's default).
- Preference order: same model and year → same generation (when known) → all years of the
  model, labelled as a broad group.
- Fewer than 3 comparable ads: **"Insufficient price data"** with the count.
- Condition groups are never blended. If you have not picked one, the largest group is used
  and named on the card.
- Every answer records the data date, `basis: "asking_price"`, the sample size and the
  fallback used.

**Dealer CSV** (second local input):

```csv
make,model,year,trim,condition,price_lkr,observed_date,source,source_id
Toyota,Yaris,2021,G,Used,11500000,2026-12-01,My Dealer,stock-104
```

**Extra ads (`data/raw/extra-ads.csv`, local only).** `make import` adds this file
automatically when it exists; it uses the dealer CSV format above. On the owner's Mac it was
filled on 2026-12-17 from ikman.lk's public car search pages (ikman's
<https://ikman.lk/llms.txt> invites assistants to fetch those pages), about 50 newest ads per
model, for the catalogue models the snapshot does not cover. Only make, model, year,
condition, asking price and the ad id are kept: no seller, phone, location or photo. The file
and the helper that wrote it live in the git-ignored `data/` folder and are not redistributed.
These are asking prices on one day, not sale prices.

**Not used in v1, on purpose:**

- *A scraper in this repository.* ikman.lk's and riyasewana.com's terms ask for written
  permission to copy or store their material (<https://ikman.lk/en/terms>,
  <https://riyasewana.com/terms.php>), so no scraper and no ad data are committed here. See
  "Extra ads" above for what the owner's local copy does. Contacts for an approved feed:
  support@ikman.lk, info@riyasewana.com.
- *Reef API* (<https://reefapi.com/ikman-api>): a third-party paid endpoint
  (`POST /ikman/v1/search`, cars category 392). No adapter is implemented. Read its current
  authentication, pagination, pricing and reuse terms before adding one; keep the key in a
  server-side environment variable and never call it automatically.
- *terminal.lk and pricemart.lk*: reference pages for a sanity check by eye, not data inputs.

## Privacy: what leaves the phone

1. The photo is decoded to pixels in the browser. The original file, with its EXIF and GPS, is
   never uploaded.
2. The plate detector runs on the phone (ONNX Runtime Web, model served by the Mac).
3. You review the black boxes: move, resize, add, remove, zoom. The screen always says whether
   masking is **Automatic**, **Automatic + your edits** or **Manual**.
4. If the detector cannot run, the app switches to manual masking and says so. It never sends
   the original instead.
5. Send is locked until you tick the review box. Then a new, smaller canvas is drawn with the
   boxes painted into the pixels, read back to confirm they are black, and encoded as a fresh JPEG.
6. The Mac re-encodes that JPEG from pixels again before storing it or showing it to the model.

No plate OCR, plate ids, location or seller data exist anywhere in the app. A
Content-Security-Policy stops the page from contacting any host but the Mac.

### Plate detector

- Model: `yolo-v9-t-640-license-plates-end2end.onnx` from
  [ankandrew/open-image-models](https://github.com/ankandrew/open-image-models) (repository
  licence: MIT). It is a YOLOv9 architecture; the original YOLOv9 code is GPL-3.0, so check
  both before redistributing the weights. The file is downloaded by a script and not committed here.
- Input `images`: float32 `[1,3,640,640]`, RGB, 0–1, letterboxed with grey 114.
- Output `output0`: float32 `[N,7]` = `[batch, x1, y1, x2, y2, class, score]` in the 640×640
  letterboxed frame. Checked against the project's own pre/post-processing code and by running it.
- The whole photo is checked, then four overlapping quarters, to catch small background plates.
  The score threshold is low (0.25) on purpose, and each box is grown by 20%.
- It was trained mostly on non-Sri-Lankan plates. Always check the result yourself.

## Look and sound

- **Sunset theme** (default): dark purple with a pink-to-gold glow, built from CSS gradients
  only. **Classic** (plain black and white, hard edges) is one tap away in the **Me** tab.
- **Sounds and music** are original and generated in the browser with Web Audio
  (`web/src/lib/sound.js`): a sound for each kind of tap, a shutter, a price reveal, a save
  chime, a badge chime, and a looping four-chord synth track. There are no audio files and
  nothing is taken from any game or console.
- Audio starts after the first tap (browsers require that), stops when the page is in the
  background, and can be switched off with **Sound on/off** in the header or separately in **Me**.
- The audio has not been listened to on a real phone yet; only "it runs without errors" was
  checked in a headless browser.

## Install on the phone (PWA)

LakhSpot is a Progressive Web App: it can sit on the home screen and open full-screen like an
app, with no App Store.

1. Open the trusted HTTPS address in **Safari** (after the certificate steps above).
2. Tap **Share** → **Add to Home Screen** → **Add**. (Android Chrome: menu → **Install app**.)
3. Open LakhSpot from the new icon.

A service worker (`web/public/sw.js`) keeps the app shell, the plate detector and its model on
the phone so it opens fast. It never stores `/api/` data. Scanning, prices, the garage and
login still need the Mac (and Supabase) to be reachable; with no connection the app opens and
says "Not connected". Checked in a headless desktop browser only (manifest and icons served,
worker active, shell opens offline). Installing on a real iPhone has not been tried.

## Game rules

- One scoring entry per player and make/model. Scanning the same model again saves a sighting
  but adds no model and no value. One exception: a car collected with no price takes its value
  from the first later sighting of that model that has one; after that it never changes.
- Rank = number of different models. Equal counts share a rank (1, 1, 3).
- Garage value (sum of saved asking-price estimates) is shown separately and never affects rank.
- A car with no price still counts as a model; the garage shows how many entries have a value.
- The recogniser's answer is always a question ("Is this a Suzuki Wagon R?"). No price is
  shown and nothing can be saved until the player confirms or picks another model.
- **Rarity and spot points.** Each model has a hand-set tier in
  `internal/catalogue/models.json` (`rarity`): common 1 point, uncommon 2, rare 3, exotic 5.
  The tiers are game labels chosen by hand, not market data; edit the file to change them.
- **Badges** (11): First Spot, Five Up, Ten Up, Quarter Century, Rare Find, Rare Hunter,
  Unicorn, Brand Loyal, Regular, Crore Club, Ten Crore Club. The garage shows progress.
- Spot points and badges are shown beside the score and never change rank.
- The estimate is stored with the sighting, so refreshing the catalogue does not rewrite scores.

## Where things live

| Path | Contents |
| --- | --- |
| `data/garage.json` | Players and sightings (local mode). `{"schemaVersion":1,"players":[],"sightings":[]}` when fresh. |
| `data/sessions.json` | Hashes of session cookies. |
| `data/images/` | Plate-masked photos, one per saved sighting. `pending/` holds unsaved scans for up to an hour. |
| `data/catalogue/observations.json` | Normalised asking-price observations. |
| `data/raw/` | The downloaded snapshot. |
| `data/certs/` | HTTPS certificate and key for this Mac. |
| `.env` | Optional settings and Supabase keys. |

All of `data/` and `.env` are git-ignored. Back up `data/` to keep your garage.

## Development

```sh
make run                       # Go server on https://localhost:8443
npm --prefix web run dev       # Vite on http://localhost:5173, forwards /api to the Go server
LAKHSPOT_INSECURE_HTTP=1 ./bin/lakhspot   # plain HTTP on 127.0.0.1 only, no certificate needed
```

Stack: Svelte 5 + Vite (plain JavaScript and CSS) and Go `net/http`. One Go dependency
(`skip2/go-qrcode`, to draw the QR code on the Mac).

### Docker (optional)

```sh
LAKHSPOT_PUBLIC_HOSTS="$(ipconfig getifaddr en0),$(scutil --get LocalHostName).local" docker compose up --build
```

Ollama still runs on the Mac itself. Run the certificate and model steps first.

## Test status

**Ran on the development Mac (17 Dec 2026):**

- `go test ./...`: catalogue aliases (Vitz ≠ Yaris), import rules, quantiles and fallbacks,
  concurrent saves and retries, restart persistence, scoring and ties, and a full API flow.
- Real import of the real snapshot (table above).
- A real priced cohort checked against the input JSON by an independent calculation:
  Wagon R 2015, condition not stated: 15 ads, median Rs 60.5 lakh, middle half 59.1–62.9 lakh.
- `npm --prefix web run build` and the frontend unit tests.
- The full phone flow in a headless desktop browser at iPhone size against the real server
  over HTTPS: camera open/capture/retake/stop, photo picker, the real plate detector on a real
  photo with a visible plate, mask add/drag/zoom, upload contents, price card, save, repeat
  scan, two players, leaderboard, detector failure → manual mode, camera denied, QR page.
- The upload was captured and decoded: plate area is black, the rest of the car is intact,
  no EXIF/GPS, one JPEG plus two form fields.
- Real `gemma3:4b` through the real server on two masked test photos: the pipeline works
  (4 to 9 seconds per scan, valid structured answers), but **both answers were wrong and
  overconfident**: a Toyota Aqua was called a Yaris (95%), a Wagon R Stingray a Hustler (95%).
  Treat the recogniser's answer as a suggestion and use **Wrong car?** to correct it. A larger
  model can be tried with `OLLAMA_MODEL` in `.env` (for example `gemma3:12b`).
- Supabase mode against a real Supabase project, through the API with curl (not the phone
  screens): sign-up, log out, wrong password refused, log in, scan, save, a repeated save
  request not counted twice, garage and leaderboard read back from Supabase.

- The always-confirm step, rarity points and badges: Go test for points, badges and rank, and
  the browser flow re-run (37 checks pass) including "no price before the player confirms",
  the unlocked-badge message and the garage badge list.
- Prices from the extra-ads import, read back through the running server: Yaris 2024
  reconditioned Rs 89.6 lakh (14 ads), Aqua 2015 used Rs 82.6 lakh (7 ads), Prius 2016 used
  Rs 128 lakh (4 ads), Fit all years used Rs 74 lakh (49 ads). Not cross-checked by hand
  against the site.

**Used a fixture, not the real thing:**

- In the browser flow, car recognition answers came from a stand-in for Ollama (fixed JSON replies).
- The camera in the browser test was the browser's fake camera device.
- "Ollama unavailable" was tested by pointing the server at a closed port.

**Not tested yet:**

- A physical iPhone: the certificate trust steps, Safari camera permission, detector speed and
  memory on the phone, one-handed layout on a real screen.
- A real car on a real road, and Sri Lankan plates in particular.
- The Docker image build.
