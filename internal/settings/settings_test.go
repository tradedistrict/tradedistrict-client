package settings

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tradedistrict/client/internal/app"
	"tradedistrict/client/internal/config"
)

func setup(t *testing.T, apiBase string) (*Server, *app.App, string) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "config.json")
	c := config.Defaults()
	c.APIBase = apiBase
	config.Save(cfgPath, c)
	a := app.New(cfgPath, "test", log.New(io.Discard, "", 0))
	a.Candidates = func() []string { return nil }
	return NewForTest(a, "127.0.0.1:5555", "secret"), a, root
}

func do(s *Server, method, target string, form url.Values) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, "http://127.0.0.1:5555"+target, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestAuth(t *testing.T) {
	s, _, _ := setup(t, "http://127.0.0.1:1")
	if w := do(s, "GET", "/", nil); w.Code != 403 {
		t.Fatalf("no key: %d", w.Code)
	}
	if w := do(s, "GET", "/?key=wrong", nil); w.Code != 403 {
		t.Fatalf("wrong key: %d", w.Code)
	}
	if w := do(s, "POST", "/sync", url.Values{"key": {"nope"}}); w.Code != 403 {
		t.Fatalf("post without key: %d", w.Code)
	}
	r := httptest.NewRequest("GET", "http://evil.example/?key=secret", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("foreign Host accepted")
	}
	w = do(s, "GET", "/?key=secret", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "PvP Alliance") {
		t.Fatalf("page: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Could not load the list of auction houses") {
		t.Fatal("fallback hint missing")
	}
}

func TestHousesFromAPI(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/addon/houses" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`[{"id":110,"label":"PvP Alliance","available":true},{"id":111,"label":"PvP Horde","available":false}]`))
	}))
	defer ts.Close()
	s, _, _ := setup(t, ts.URL)
	body := do(s, "GET", "/?key=secret", nil).Body.String()
	if !strings.Contains(body, "PvP Horde (no data yet)") || strings.Contains(body, "Could not load") {
		t.Fatal("houses not rendered from API")
	}
}

func TestSaveValidatesWowDir(t *testing.T) {
	s, a, root := setup(t, "http://127.0.0.1:1")
	form := url.Values{"key": {"secret"}, "wowDir": {filepath.Join(root, "nope")}, "house": {"110"}, "interval": {"30"}}
	w := do(s, "POST", "/save", form)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "folder not found") {
		t.Fatalf("bad dir accepted: %d", w.Code)
	}
	if a.Config().IntervalMinutes != 60 {
		t.Fatal("config changed despite error")
	}

	wowRoot := filepath.Join(root, "World of Warcraft")
	os.MkdirAll(filepath.Join(wowRoot, "_forever_", "Interface", "AddOns"), 0o755)
	form.Set("wowDir", wowRoot) // the parent folder is normalized to _forever_
	w = do(s, "POST", "/save", form)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", w.Code, w.Body.String())
	}
	c := a.Config()
	if c.WowDir != filepath.Join(wowRoot, "_forever_") || c.IntervalMinutes != 30 || c.AutoUpdateAddon {
		t.Fatalf("config %+v", c)
	}
	saved, _ := config.Load(a.ConfigPath())
	if saved.WowDir != c.WowDir {
		t.Fatal("config not saved to disk")
	}
}

func TestDetect(t *testing.T) {
	s, _, _ := setup(t, "http://127.0.0.1:1")
	s.Detected = func() string { return `D:\World of Warcraft\_forever_` }
	body := do(s, "POST", "/detect", url.Values{"key": {"secret"}}).Body.String()
	if !strings.Contains(body, `value="D:\World of Warcraft\_forever_"`) {
		t.Fatal("detected folder not filled in")
	}
}
