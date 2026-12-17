// Command server runs LakhSpot: the compiled frontend, the same-origin API,
// price lookups, the local vision call and the garage store.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sharindanic/lakhspot/internal/catalogue"
	"github.com/sharindanic/lakhspot/internal/httpapi"
	"github.com/sharindanic/lakhspot/internal/store"
	"github.com/sharindanic/lakhspot/internal/vision"
)

func main() {
	loadDotEnv(".env")
	dataDir := env("LAKHSPOT_DATA", "data")
	webDir := env("LAKHSPOT_WEB", filepath.Join("web", "dist"))
	port := env("LAKHSPOT_PORT", "8443")
	setupPort := env("LAKHSPOT_SETUP_PORT", "8080")
	insecure := os.Getenv("LAKHSPOT_INSECURE_HTTP") == "1"
	certFile := filepath.Join(dataDir, "certs", "cert.pem")
	keyFile := filepath.Join(dataDir, "certs", "key.pem")
	caFile := filepath.Join(dataDir, "certs", "rootCA.pem")

	cat, err := catalogue.Load()
	must(err, "catalogue")
	must(os.MkdirAll(dataDir, 0o700), "data directory")
	sessions, err := store.OpenSessions(filepath.Join(dataDir, "sessions.json"))
	must(err, "sessions")

	var st store.Store
	var auth *store.SupabaseAuth
	storeTag := "file"
	sbURL, sbAnon, sbSecret := os.Getenv("SUPABASE_URL"), os.Getenv("SUPABASE_ANON_KEY"), os.Getenv("SUPABASE_SECRET_KEY")
	if sbURL != "" || sbAnon != "" || sbSecret != "" {
		if sbURL == "" || sbAnon == "" || sbSecret == "" {
			log.Fatal("Supabase is half configured: set SUPABASE_URL, SUPABASE_ANON_KEY and SUPABASE_SECRET_KEY, or none of them.")
		}
		st, auth, storeTag = store.OpenSupabase(sbURL, sbSecret), store.OpenSupabaseAuth(sbURL, sbAnon, sbSecret), "supabase"
		if _, _, err := st.Snapshot(context.Background()); err != nil {
			log.Fatalf("Supabase is configured but not usable: %v\nDid you run supabase/schema.sql in the SQL editor?", err)
		}
	} else {
		st, err = store.OpenFile(filepath.Join(dataDir, "garage.json"))
		must(err, "garage store")
	}

	var leaf *x509.Certificate
	if !insecure {
		pair, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			log.Fatalf("No HTTPS certificate in %s.\nRun ./scripts/setup-certs.sh first (see README).", filepath.Dir(certFile))
		}
		leaf, _ = x509.ParseCertificate(pair.Certificate[0])
	}
	scheme := "https"
	if insecure {
		scheme = "http"
	}
	joinURLs := func() []httpapi.JoinURL {
		var out []httpapi.JoinURL
		add := func(host, kind string) {
			ok := insecure || (leaf != nil && leaf.VerifyHostname(host) == nil)
			out = append(out, httpapi.JoinURL{URL: scheme + "://" + net.JoinHostPort(host, port), Kind: kind, CertOK: ok})
		}
		if !insecure {
			for _, ip := range lanHosts() {
				add(ip, "ip")
			}
			if h := localHostname(); h != "" {
				add(h, "hostname")
			}
		}
		add("localhost", "localhost")
		return out
	}
	setupURL := func() string {
		if insecure {
			return ""
		}
		if ips := lanHosts(); len(ips) > 0 {
			return "http://" + net.JoinHostPort(ips[0], setupPort)
		}
		return ""
	}

	vis := vision.New(env("OLLAMA_URL", "http://127.0.0.1:11434"), env("OLLAMA_MODEL", "gemma3:4b"), cat)
	api, err := httpapi.New(httpapi.Config{DataDir: dataDir, WebDir: webDir, HTTPS: !insecure,
		JoinURLs: joinURLs, SetupURL: setupURL, Auth: auth, StoreTag: storeTag}, cat, st, sessions, vis)
	must(err, "server")

	go func() {
		for range time.Tick(10 * time.Minute) {
			api.SweepPending()
		}
	}()

	addr := ":" + port
	if insecure {
		addr = "127.0.0.1:" + port // plain HTTP never leaves this Mac
	}
	main := &http.Server{Addr: addr, Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second}
	var setup *http.Server
	if !insecure {
		setup = &http.Server{Addr: ":" + setupPort, Handler: setupHandler(caFile, joinURLs), ReadHeaderTimeout: 10 * time.Second}
		go func() {
			if err := setup.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("phone setup page not available on port %s: %v", setupPort, err)
			}
		}()
	}
	go func() {
		var err error
		if insecure {
			err = main.ListenAndServe()
		} else {
			err = main.ListenAndServeTLS(certFile, keyFile)
		}
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	fmt.Printf("\nLakhSpot is running. Players: %s. Garage store: %s.\n", map[bool]string{true: "Supabase accounts", false: "anonymous (no login)"}[auth != nil], storeTag)
	fmt.Printf("On this Mac:   %s://localhost:%s\n", scheme, port)
	for _, u := range joinURLs() {
		if u.Kind == "localhost" {
			continue
		}
		warn := ""
		if !u.CertOK {
			warn = "   <- certificate does NOT cover this address: run ./scripts/setup-certs.sh again"
		}
		fmt.Printf("On the phone:  %s%s\n", u.URL, warn)
	}
	if s := setupURL(); s != "" {
		fmt.Printf("First time on a phone (trust the certificate): %s\n", s)
	}
	if ok, detail := vis.Ping(context.Background()); !ok {
		fmt.Printf("Note: %s. Scans will fall back to choosing the model by hand.\n", detail)
	}
	fmt.Println("Press Ctrl+C to stop.")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	main.Shutdown(ctx)
	if setup != nil {
		setup.Shutdown(ctx)
	}
	fmt.Println("\nStopped.")
}

// setupHandler is the plain-HTTP helper a new phone opens once. It serves the
// local CA's public certificate (never its key) and the trust steps.
func setupHandler(caFile string, joinURLs func() []httpapi.JoinURL) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/rootCA.pem", func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile(caFile)
		if err != nil || strings.Contains(string(raw), "PRIVATE KEY") {
			http.Error(w, "No CA certificate. Run ./scripts/setup-certs.sh on the Mac.", 404)
			return
		}
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", `attachment; filename="lakhspot-rootCA.pem"`)
		w.Write(raw)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		app := ""
		for _, u := range joinURLs() {
			if u.Kind == "ip" {
				app = u.URL
				break
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>LakhSpot phone setup</title>
<style>body{background:#000;color:#fff;font:18px/1.5 -apple-system,system-ui,sans-serif;margin:0;padding:24px;max-width:560px}
a.btn{display:block;background:#fff;color:#000;font-weight:800;text-align:center;padding:18px;margin:18px 0;text-decoration:none;text-transform:uppercase;letter-spacing:.04em}
li{margin:10px 0}h1{font-size:28px;text-transform:uppercase}small{color:#aaa}</style>
<h1>Trust this Mac</h1>
<p>Do this once per iPhone so the camera works over your Wi-Fi.</p>
<ol>
<li>Open this page in <b>Safari</b> and tap the button below. Choose <b>Allow</b>.</li>
<li>Open <b>Settings</b>. Tap <b>Profile Downloaded</b>, then <b>Install</b>.</li>
<li>Go to <b>Settings &rsaquo; General &rsaquo; About &rsaquo; Certificate Trust Settings</b> and switch on the <b>mkcert</b> certificate.</li>
<li>Come back and tap <b>Open LakhSpot</b>.</li>
</ol>
<a class="btn" href="/rootCA.pem">1. Download certificate</a>
<a class="btn" href="%s">4. Open LakhSpot</a>
<small>The certificate only proves that this Mac is this Mac. Remove it any time in Settings &rsaquo; General &rsaquo; VPN &amp; Device Management.</small>`, html.EscapeString(app))
	})
	return mux
}

// lanHosts lists this machine's private IPv4 addresses (Wi-Fi first).
func lanHosts() []string {
	if v := os.Getenv("LAKHSPOT_PUBLIC_HOSTS"); v != "" {
		var out []string
		for _, h := range strings.Split(v, ",") {
			if h = strings.TrimSpace(h); h != "" && net.ParseIP(h) != nil {
				out = append(out, h)
			}
		}
		return out
	}
	var out []string
	ifaces, _ := net.Interfaces()
	for _, in := range ifaces {
		if in.Flags&net.FlagUp == 0 || in.Flags&net.FlagLoopback != 0 || in.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		addrs, _ := in.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip := n.IP.To4(); ip != nil && ip.IsPrivate() {
					out = append(out, ip.String())
				}
			}
		}
	}
	return out
}

func localHostname() string {
	if v := os.Getenv("LAKHSPOT_PUBLIC_HOSTS"); v != "" {
		for _, h := range strings.Split(v, ",") {
			if h = strings.TrimSpace(h); h != "" && net.ParseIP(h) == nil {
				return h
			}
		}
		return ""
	}
	h, err := os.Hostname()
	if err != nil || h == "" {
		return ""
	}
	if !strings.Contains(h, ".") {
		h += ".local"
	}
	return h
}

// loadDotEnv reads KEY=VALUE lines; real environment variables win.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}
