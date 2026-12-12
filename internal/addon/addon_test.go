package addon

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

func goodZip(t *testing.T, version string) []byte {
	return makeZip(t, map[string]string{
		"TradeDistrict/":                  "",
		"TradeDistrict/TradeDistrict.toc": "## Version: " + version + "\nCore.lua\n",
		"TradeDistrict/Core.lua":          "-- " + version,
		"TradeDistrict/Data/Recipes.lua":  "TD_RECIPES = {}",
	})
}

func hexSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func addonsDir(t *testing.T) string {
	d := filepath.Join(t.TempDir(), "Interface", "AddOns")
	os.MkdirAll(d, 0o755)
	// A neighbour addon that must never be touched.
	os.MkdirAll(filepath.Join(d, "Auctionator"), 0o755)
	os.WriteFile(filepath.Join(d, "Auctionator", "Auctionator.toc"), []byte("keep"), 0o644)
	return d
}

func checkNeighbour(t *testing.T, d string) {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(d, "Auctionator", "Auctionator.toc")); err != nil || string(b) != "keep" {
		t.Fatal("another addon folder was touched")
	}
	entries, _ := os.ReadDir(d)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".td-") {
			t.Fatalf("leftover temp folder %s", e.Name())
		}
	}
}

func TestCleanEntry(t *testing.T) {
	bad := []string{"/TradeDistrict/x.lua", `C:\TradeDistrict\x.lua`, "TradeDistrict/../evil.lua", "../TradeDistrict/x",
		"Other/x.lua", "TradeDistrict/./x", `TradeDistrict\..\..\x`, "", "TradeDistrictX/a.lua"}
	for _, b := range bad {
		if _, err := cleanEntry(b); err == nil {
			t.Errorf("accepted %q", b)
		}
	}
	for _, g := range []string{"TradeDistrict/", "TradeDistrict/a/b.lua", `TradeDistrict\a.lua`} {
		if _, err := cleanEntry(g); err != nil {
			t.Errorf("rejected %q: %v", g, err)
		}
	}
}

func TestZipSlipRejected(t *testing.T) {
	cases := map[string]map[string]string{
		"dotdot":   {"TradeDistrict/TradeDistrict.toc": "x", "TradeDistrict/../../evil.lua": "x"},
		"absolute": {"TradeDistrict/TradeDistrict.toc": "x", "/evil.lua": "x"},
		"drive":    {"TradeDistrict/TradeDistrict.toc": "x", "C:/evil.lua": "x"},
		"no top":   {"TradeDistrict.toc": "x"},
		"no toc":   {"TradeDistrict/Core.lua": "x"},
		"extra":    {"TradeDistrict/TradeDistrict.toc": "x", "Auctionator/Auctionator.toc": "x"},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			d := addonsDir(t)
			u := &Updater{AddOnsDir: d}
			if err := u.Install(makeZip(t, files)); err == nil {
				t.Fatal("install accepted a bad zip")
			}
			if _, err := os.Stat(filepath.Join(d, Folder)); err == nil {
				t.Fatal("addon folder created from bad zip")
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(d), "evil.lua")); err == nil {
				t.Fatal("zip slip wrote outside")
			}
			checkNeighbour(t, d)
		})
	}
}

func TestInstallFreshAndReplace(t *testing.T) {
	d := addonsDir(t)
	u := &Updater{AddOnsDir: d}
	if err := u.Install(goodZip(t, "0.1.0")); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(d, Folder, "Stale.lua"), []byte("old"), 0o644)
	if err := u.Install(goodZip(t, "0.2.0")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(d, Folder, "Core.lua"))
	if string(b) != "-- 0.2.0" {
		t.Fatalf("got %q", b)
	}
	if _, err := os.Stat(filepath.Join(d, Folder, "Stale.lua")); err == nil {
		t.Fatal("old files kept after swap")
	}
	if _, err := os.Stat(filepath.Join(d, Folder, "Data", "Recipes.lua")); err != nil {
		t.Fatal("nested file missing")
	}
	checkNeighbour(t, d)
}

func TestInstallRestoresOnFailure(t *testing.T) {
	d := addonsDir(t)
	u := &Updater{AddOnsDir: d}
	if err := u.Install(goodZip(t, "0.1.0")); err != nil {
		t.Fatal(err)
	}
	calls := 0
	u.rename = func(o, n string) error {
		calls++
		if calls == 2 { // moving the new folder into place
			return errors.New("access denied")
		}
		return os.Rename(o, n)
	}
	if err := u.Install(goodZip(t, "0.2.0")); err == nil {
		t.Fatal("expected failure")
	}
	b, err := os.ReadFile(filepath.Join(d, Folder, "Core.lua"))
	if err != nil || string(b) != "-- 0.1.0" {
		t.Fatalf("old addon not restored: %q %v", b, err)
	}
	checkNeighbour(t, d)
}

func TestCleanupRestoresOrphanBackup(t *testing.T) {
	d := addonsDir(t)
	os.MkdirAll(filepath.Join(d, Folder+".td-backup-dead"), 0o755)
	os.WriteFile(filepath.Join(d, Folder+".td-backup-dead", "Core.lua"), []byte("old"), 0o644)
	os.MkdirAll(filepath.Join(d, Folder+".td-staging-dead", Folder), 0o755)
	u := &Updater{AddOnsDir: d}
	u.cleanupStale(os.Rename)
	if b, _ := os.ReadFile(filepath.Join(d, Folder, "Core.lua")); string(b) != "old" {
		t.Fatal("orphan backup not restored")
	}
	checkNeighbour(t, d)
}

func manifestServer(t *testing.T, zipBytes []byte, sum string, version string) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/addon/manifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"dataFormat":1,"addon":{"version":"` + version + `","url":"/static/addon/TradeDistrict.zip","sha256":"` + sum + `"},"client":{"version":"0.1.0","url":"","sha256":""}}`))
	})
	mux.HandleFunc("/static/addon/TradeDistrict.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write(zipBytes)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func TestUpdateFromManifest(t *testing.T) {
	z := goodZip(t, "0.1.0")
	ts := manifestServer(t, z, hexSum(z), "0.1.0")
	d := addonsDir(t)
	u := &Updater{APIBase: ts.URL, AddOnsDir: d}
	ctx := context.Background()
	m, err := u.FetchManifest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if m.DataFormat != 1 || m.Addon.Version != "0.1.0" {
		t.Fatalf("manifest %+v", m)
	}
	v, changed, err := u.Update(ctx, m, "")
	if err != nil || !changed || v != "0.1.0" {
		t.Fatalf("update: %v %v %v", v, changed, err)
	}
	v, changed, err = u.Update(ctx, m, "0.1.0")
	if err != nil || changed || v != "0.1.0" {
		t.Fatalf("same version should be a no-op: %v %v %v", v, changed, err)
	}
	// Folder deleted by the player: reinstall even if the version matches.
	os.RemoveAll(filepath.Join(d, Folder))
	if _, changed, _ = u.Update(ctx, m, "0.1.0"); !changed {
		t.Fatal("missing folder not reinstalled")
	}
	checkNeighbour(t, d)
}

func TestUpdateSHA256Mismatch(t *testing.T) {
	z := goodZip(t, "0.2.0")
	ts := manifestServer(t, z, strings.Repeat("0", 64), "0.2.0")
	d := addonsDir(t)
	u := &Updater{APIBase: ts.URL, AddOnsDir: d}
	m, err := u.FetchManifest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	v, changed, err := u.Update(context.Background(), m, "0.1.0")
	if err == nil || changed || v != "0.1.0" {
		t.Fatalf("mismatch accepted: %v %v %v", v, changed, err)
	}
	if _, err := os.Stat(filepath.Join(d, Folder)); err == nil {
		t.Fatal("installed despite bad checksum")
	}
	checkNeighbour(t, d)
}

func TestResolve(t *testing.T) {
	if got, _ := resolve("https://tradedistrict.app", "/static/a.zip"); got != "https://tradedistrict.app/static/a.zip" {
		t.Fatal(got)
	}
	if _, err := resolve("https://tradedistrict.app", "file:///C:/x.zip"); err == nil {
		t.Fatal("file URL accepted")
	}
}
