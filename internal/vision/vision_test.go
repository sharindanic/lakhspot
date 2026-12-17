package vision

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sharindanic/lakhspot/internal/catalogue"
)

func client(url string) *Client {
	cat, _ := catalogue.Load()
	return New(url, "gemma3:4b", cat)
}

func TestValidate(t *testing.T) {
	c := client("http://x")
	cases := []struct {
		name, in, status string
		n                int
	}{
		{"confident", `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"toyota-aqua","generationId":"gen1","confidence":0.9}]}`, StatusIdentified, 1},
		{"close call", `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"toyota-aqua","confidence":0.8},{"modelKey":"toyota-vitz","confidence":0.7}]}`, StatusAmbiguous, 2},
		{"low confidence", `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"honda-fit","confidence":0.4}]}`, StatusAmbiguous, 1},
		{"invented car is dropped", `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"tesla-cybertruck","confidence":0.99}]}`, StatusUnknown, 0},
		{"unknown flag wins", `{"isCar":true,"unknown":true,"candidates":[{"modelKey":"honda-fit","confidence":0.9}]}`, StatusUnknown, 0},
		{"not a car", `{"isCar":false,"unknown":false,"candidates":[{"modelKey":"honda-fit","confidence":0.9}]}`, StatusNotACar, 0},
		{"prose", `I think this is a Toyota worth Rs 5,000,000`, StatusFailed, 0},
		{"missing field", `{"candidates":[]}`, StatusFailed, 0},
		{"percent scale", `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"honda-fit","confidence":92}]}`, StatusIdentified, 1},
	}
	for _, tc := range cases {
		r := c.Validate(tc.in)
		if r.Status != tc.status || len(r.Candidates) != tc.n {
			t.Errorf("%s: got %s with %d candidates", tc.name, r.Status, len(r.Candidates))
		}
	}
	r := c.Validate(`{"isCar":true,"unknown":false,"candidates":[{"modelKey":"toyota-aqua","generationId":"gen9","confidence":0.9}]}`)
	if r.Candidates[0].GenerationID != "" {
		t.Error("a generation that is not in the catalogue must be discarded")
	}
}

func TestIdentifyAgainstFakeOllama(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{"content": `{"isCar":true,"unknown":false,"candidates":[{"modelKey":"suzuki-wagon-r","generationId":"mh55","confidence":0.88}]}`}})
	}))
	defer srv.Close()
	r := client(srv.URL).Identify(context.Background(), []byte("jpeg"))
	if r.Status != StatusIdentified || r.Candidates[0].Model != "Wagon R" || r.Candidates[0].Generation == "" {
		t.Fatalf("%+v", r)
	}
	raw, _ := json.Marshal(got)
	for _, banned := range []string{"price in", "LKR", "rupee", "lakh"} {
		if strings.Contains(strings.ToLower(string(raw)), strings.ToLower(banned)) {
			t.Errorf("the request must not ask the model about prices (found %q)", banned)
		}
	}
	if got["stream"] != false || got["format"] == nil {
		t.Error("expected a non-streaming structured request")
	}
}

func TestOllamaDown(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens here any more
	c := client(url)
	if r := c.Identify(context.Background(), []byte("x")); r.Status != StatusUnavailable {
		t.Fatalf("status = %s", r.Status)
	}
	if ok, _ := c.Ping(context.Background()); ok {
		t.Fatal("ping must fail")
	}
}
