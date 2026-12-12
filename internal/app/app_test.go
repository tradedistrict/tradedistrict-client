package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tradedistrict/client/internal/config"
)

const data = "-- Trade District price data for WoW Forever.\nTradeDistrictData = {\n  format = 1,\n  items = {},\n}\n"

func zipBytes(t *testing.T) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("TradeDistrict/TradeDistrict.toc")
	w.Write([]byte("## Title: Trade District\n"))
	zw.Close()
	return buf.Bytes()
}

func TestSyncOnceEndToEnd(t *testing.T) {
	z := zipBytes(t)
	sum := sha256.Sum256(z)
	var dataHits, notModified int
	mux := http.NewServeMux()
	mux.HandleFunc("/api/addon/data.lua", func(w http.ResponseWriter, r *http.Request) {
		dataHits++
		if r.Header.Get("If-None-Match") == `"e1"` {
			notModified++
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"e1"`)
		w.Write([]byte(data))
	})
	mux.HandleFunc("/api/addon/manifest", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"dataFormat":1,"addon":{"version":"0.1.0","url":"/z.zip","sha256":"` + hex.EncodeToString(sum[:]) + `"}}`))
	})
	mux.HandleFunc("/z.zip", func(w http.ResponseWriter, r *http.Request) { w.Write(z) })
	ts := httptest.NewServer(mux)
	defer ts.Close()

	root := t.TempDir()
	wowDir := filepath.Join(root, "World of Warcraft", "_forever_")
	os.MkdirAll(filepath.Join(wowDir, "Interface"), 0o755)
	cfgPath := filepath.Join(root, "cfg", "config.json")
	c := config.Defaults()
	c.APIBase = ts.URL
	config.Save(cfgPath, c)

	a := New(cfgPath, "test", log.New(io.Discard, "", 0))
	a.Candidates = func() []string { return []string{filepath.Join(root, "nope"), wowDir} }
	a.Backoff = []time.Duration{}
	a.SyncOnce(context.Background())
	st := a.Status()
	if st.PriceError != "" || st.AddonError != "" {
		t.Fatalf("errors: %+v", st)
	}
	if !strings.HasPrefix(st.Summary(), "Prices synced ") {
		t.Fatalf("summary %q", st.Summary())
	}
	got := a.Config()
	if got.WowDir != wowDir || got.DataETag != `"e1"` || got.ETagHouse != 110 || got.InstalledAddonVersion != "0.1.0" {
		t.Fatalf("config %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(wowDir, "Interface", "AddOns", "TradeDistrict_Data", "Data.lua")); string(b) != data {
		t.Fatal("Data.lua missing")
	}
	if _, err := os.Stat(filepath.Join(wowDir, "Interface", "AddOns", "TradeDistrict", "TradeDistrict.toc")); err != nil {
		t.Fatal("addon not installed")
	}

	a.SyncOnce(context.Background())
	if notModified != 1 || dataHits != 2 {
		t.Fatalf("hits=%d 304s=%d", dataHits, notModified)
	}
	// Changing house drops the ETag.
	a.UpdateConfig(func(c *config.Config) { c.House = 111 })
	if a.Config().DataETag != "" {
		t.Fatal("etag kept after house change")
	}
}

func TestNoWowDir(t *testing.T) {
	root := t.TempDir()
	a := New(filepath.Join(root, "config.json"), "test", log.New(io.Discard, "", 0))
	a.Candidates = func() []string { return nil }
	a.SyncOnce(context.Background())
	if !strings.Contains(a.Status().Summary(), "WoW folder not found") {
		t.Fatalf("got %q", a.Status().Summary())
	}
}
