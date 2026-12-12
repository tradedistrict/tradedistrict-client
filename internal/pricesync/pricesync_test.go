package pricesync

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

const sample = `-- Trade District price data for WoW Forever. Written by the Trade District client; do not edit.
TradeDistrictData = {
  format = 1,
  generated = 1764885905,
  pricesAt = 1764885902,
  house = 110,
  houseLabel = "PvP Alliance",
  items = {
    ["12640"] = {5300505, 5416555, 5481489, 5200000, 5900758, 8.5, 10},
  },
}
`

func TestTOCExactText(t *testing.T) {
	want := "## Interface: 16001\n## Title: Trade District Data\n## Notes: Prices from tradedistrict.app, kept up to date by the Trade District client.\n## Author: Trade District\n## Version: 1\nData.lua\n"
	if TOC != want {
		t.Fatalf("TOC mismatch:\n%q", TOC)
	}
}

func TestValidate(t *testing.T) {
	good := []string{sample, "\xef\xbb\xbf" + sample, "TradeDistrictData = {\n  format = 1,\n}\n"}
	for _, g := range good {
		if err := Validate([]byte(g)); err != nil {
			t.Errorf("rejected good body: %v", err)
		}
	}
	bad := []string{
		"",
		"<!DOCTYPE html><html><body>502 Bad Gateway</body></html>",
		`{"error":"unknown house"}`,
		sample[:len(sample)/2],
		"-- Trade District price data\nos.execute('x')\nTradeDistrictData = {\n}\n",
		"-- Trade District price data\n",
	}
	for _, b := range bad {
		if err := Validate([]byte(b)); err == nil {
			t.Errorf("accepted bad body %q", b)
		}
	}
}

type server struct {
	hits    atomic.Int32
	etag    string
	body    string
	ctype   string
	status  int
	lastINM atomic.Value
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.hits.Add(1)
	s.lastINM.Store(r.Header.Get("If-None-Match"))
	if r.URL.Path != "/api/addon/data.lua" || r.URL.Query().Get("house") != "110" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		w.Write([]byte(`{"error": "unknown house"}`))
		return
	}
	if s.status != 0 {
		w.WriteHeader(s.status)
		w.Write([]byte(s.body))
		return
	}
	if r.Header.Get("If-None-Match") == s.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	ct := s.ctype
	if ct == "" {
		ct = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("ETag", s.etag)
	w.Write([]byte(s.body))
}

func newSyncer(t *testing.T, url string) (*Syncer, string) {
	addons := filepath.Join(t.TempDir(), "Interface", "AddOns")
	os.MkdirAll(addons, 0o755)
	return &Syncer{APIBase: url, House: 110, AddOnsDir: addons}, addons
}

func TestSyncETagFlow(t *testing.T) {
	srv := &server{etag: `"v1"`, body: sample}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	s, addons := newSyncer(t, ts.URL+"/")
	ctx := context.Background()

	res, err := s.Sync(ctx, `"stale-but-no-file"`)
	if err != nil {
		t.Fatal(err)
	}
	if inm := srv.lastINM.Load().(string); inm != "" {
		t.Fatalf("sent If-None-Match %q without a Data.lua on disk", inm)
	}
	if !res.Changed || res.ETag != `"v1"` {
		t.Fatalf("first sync %+v", res)
	}
	_, tocPath, dataPath := Paths(addons)
	if b, _ := os.ReadFile(dataPath); string(b) != sample {
		t.Fatal("Data.lua content differs from body")
	}
	if b, _ := os.ReadFile(tocPath); string(b) != TOC {
		t.Fatal("toc content wrong")
	}

	st1, _ := os.Stat(dataPath)
	res2, err := s.Sync(ctx, res.ETag)
	if err != nil {
		t.Fatal(err)
	}
	if srv.lastINM.Load().(string) != `"v1"` {
		t.Fatal("If-None-Match not sent")
	}
	if res2.Changed || res2.ETag != `"v1"` {
		t.Fatalf("304 sync %+v", res2)
	}
	st2, _ := os.Stat(dataPath)
	if !st1.ModTime().Equal(st2.ModTime()) {
		t.Fatal("Data.lua rewritten on 304")
	}

	srv.etag = `"v2"`
	srv.body = sample
	res3, err := s.Sync(ctx, res2.ETag)
	if err != nil || !res3.Changed || res3.ETag != `"v2"` {
		t.Fatalf("new version: %+v %v", res3, err)
	}
}

func TestSyncRejectsNonLuaBody(t *testing.T) {
	cases := map[string]*server{
		"html page":  {etag: `"x"`, body: "<html><body>Cloudflare error</body></html>", ctype: "text/html"},
		"html plain": {etag: `"x"`, body: "<!doctype html><html>oops</html>"},
		"truncated":  {etag: `"x"`, body: sample[:100]},
	}
	for name, srv := range cases {
		t.Run(name, func(t *testing.T) {
			ts := httptest.NewServer(srv)
			defer ts.Close()
			s, addons := newSyncer(t, ts.URL)
			// An older good file must survive.
			dir, _, dataPath := Paths(addons)
			os.MkdirAll(dir, 0o755)
			os.WriteFile(dataPath, []byte(sample), 0o644)
			_, err := s.Sync(context.Background(), "")
			if !errors.Is(err, ErrInvalidBody) {
				t.Fatalf("got %v", err)
			}
			if b, _ := os.ReadFile(dataPath); string(b) != sample {
				t.Fatal("good Data.lua was overwritten")
			}
			if Retryable(err) {
				t.Fatal("invalid body should not be retried")
			}
		})
	}
}

func TestSyncHTTPErrors(t *testing.T) {
	ts := httptest.NewServer(&server{})
	defer ts.Close()
	s, addons := newSyncer(t, ts.URL)
	s.House = 999
	_, err := s.Sync(context.Background(), "")
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 404 || he.Msg != "unknown house" {
		t.Fatalf("got %v", err)
	}
	if Retryable(err) {
		t.Fatal("404 should not be retried")
	}
	if _, err := os.Stat(filepath.Join(addons, DataFolder)); err == nil {
		t.Fatal("data folder created on error")
	}
}

func TestSyncWithRetry(t *testing.T) {
	srv := &server{status: 503, body: "busy"}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	s, _ := newSyncer(t, ts.URL)
	_, err := s.SyncWithRetry(context.Background(), "", []time.Duration{time.Millisecond, time.Millisecond}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if srv.hits.Load() != 3 {
		t.Fatalf("hits = %d, want 3", srv.hits.Load())
	}

	// Network error: closed server.
	ts.Close()
	_, err = s.SyncWithRetry(context.Background(), "", []time.Duration{time.Millisecond}, nil)
	if err == nil || !Retryable(err) {
		t.Fatalf("network error should be retryable: %v", err)
	}
}
