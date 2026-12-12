// Package addon installs and updates the Trade District addon from the server manifest.
package addon

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Folder is the addon folder name, both in the zip and in Interface\AddOns.
const Folder = "TradeDistrict"

// SupportedDataFormat is the data.lua format this client understands.
const SupportedDataFormat = 1

const (
	maxZip       = 50 << 20
	maxExtracted = 200 << 20
	maxEntries   = 5000
)

// Release is one downloadable item in the manifest.
type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

// Manifest is GET {apiBase}/api/addon/manifest.
type Manifest struct {
	DataFormat int     `json:"dataFormat"`
	Addon      Release `json:"addon"`
	Client     Release `json:"client"`
}

// ManifestURL is {apiBase}/api/addon/manifest.
func ManifestURL(apiBase string) string {
	return strings.TrimRight(apiBase, "/") + "/api/addon/manifest"
}

// Updater fetches the manifest and installs the addon into AddOnsDir.
type Updater struct {
	Client    *http.Client
	APIBase   string
	AddOnsDir string
	UserAgent string

	// rename is os.Rename; tests replace it to simulate failures.
	rename func(oldpath, newpath string) error
}

func (u *Updater) client() *http.Client {
	if u.Client != nil {
		return u.Client
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

func (u *Updater) get(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if u.UserAgent != "" {
		req.Header.Set("User-Agent", u.UserAgent)
	}
	resp, err := u.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", req.URL.Path, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is too large", req.URL.Path)
	}
	return b, nil
}

// FetchManifest downloads and checks the manifest.
func (u *Updater) FetchManifest(ctx context.Context) (Manifest, error) {
	var m Manifest
	b, err := u.get(ctx, ManifestURL(u.APIBase), 1<<20)
	if err != nil {
		return m, fmt.Errorf("manifest: %w", err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("manifest is not valid JSON: %w", err)
	}
	return m, nil
}

// resolve makes a manifest URL absolute against apiBase and only allows http(s).
func resolve(apiBase, ref string) (string, error) {
	base, err := url.Parse(strings.TrimRight(apiBase, "/") + "/")
	if err != nil {
		return "", err
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	abs := base.ResolveReference(r)
	if abs.Scheme != "https" && abs.Scheme != "http" {
		return "", fmt.Errorf("unsupported download URL %q", ref)
	}
	return abs.String(), nil
}

// Update installs m.Addon when its version differs from installed. It returns the version now
// installed and whether anything changed.
func (u *Updater) Update(ctx context.Context, m Manifest, installed string) (string, bool, error) {
	rel := m.Addon
	if rel.Version == "" || rel.URL == "" || rel.SHA256 == "" {
		return installed, false, errors.New("manifest has no addon release")
	}
	if rel.Version == installed && u.installedFolderExists() {
		return installed, false, nil
	}
	dl, err := resolve(u.APIBase, rel.URL)
	if err != nil {
		return installed, false, err
	}
	zipBytes, err := u.get(ctx, dl, maxZip)
	if err != nil {
		return installed, false, fmt.Errorf("download addon: %w", err)
	}
	if err := VerifySHA256(zipBytes, rel.SHA256); err != nil {
		return installed, false, err
	}
	if err := u.Install(zipBytes); err != nil {
		return installed, false, err
	}
	return rel.Version, true, nil
}

func (u *Updater) installedFolderExists() bool {
	st, err := os.Stat(filepath.Join(u.AddOnsDir, Folder))
	return err == nil && st.IsDir()
}

// VerifySHA256 checks data against a hex digest.
func VerifySHA256(data []byte, want string) error {
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, strings.TrimSpace(want)) {
		return fmt.Errorf("addon download is damaged (sha256 %s, expected %s)", got, want)
	}
	return nil
}

// cleanEntry validates a zip entry name and returns it as a slash path, or an error for
// absolute paths, drive letters, ".." elements and anything outside the TradeDistrict folder.
func cleanEntry(name string) (string, error) {
	n := strings.ReplaceAll(name, `\`, "/")
	if n == "" || strings.HasPrefix(n, "/") || strings.Contains(n, ":") || strings.ContainsRune(n, 0) {
		return "", fmt.Errorf("unsafe path in addon zip: %q", name)
	}
	for _, el := range strings.Split(strings.TrimSuffix(n, "/"), "/") {
		if el == ".." || el == "." || el == "" {
			return "", fmt.Errorf("unsafe path in addon zip: %q", name)
		}
	}
	c := path.Clean(n)
	if c != Folder && !strings.HasPrefix(c, Folder+"/") {
		return "", fmt.Errorf("addon zip has %q outside the %s folder", name, Folder)
	}
	return c, nil
}

// Extract unpacks zipBytes into dest (which must exist), checking every entry first.
func Extract(zipBytes []byte, dest string) error {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return fmt.Errorf("addon download is not a zip: %w", err)
	}
	if len(zr.File) > maxEntries {
		return errors.New("addon zip has too many files")
	}
	var total uint64
	hasToc := false
	for _, f := range zr.File {
		c, err := cleanEntry(f.Name)
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 || (!f.Mode().IsRegular() && !f.FileInfo().IsDir()) {
			return fmt.Errorf("addon zip has a link or special file: %q", f.Name)
		}
		if c == Folder+"/"+Folder+".toc" {
			hasToc = true
		}
		total += f.UncompressedSize64
	}
	if total > maxExtracted {
		return errors.New("addon zip is too large when unpacked")
	}
	if !hasToc {
		return fmt.Errorf("addon zip has no %s/%s.toc", Folder, Folder)
	}
	var written int64
	for _, f := range zr.File {
		c, _ := cleanEntry(f.Name)
		target := filepath.Join(dest, filepath.FromSlash(c))
		if rel, err := filepath.Rel(dest, target); err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("unsafe path in addon zip: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		n, err := extractFile(f, target, maxExtracted-written)
		written += n
		if err != nil {
			return err
		}
	}
	return nil
}

func extractFile(f *zip.File, target string, limit int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = errors.New("addon zip is too large when unpacked")
	}
	return n, err
}

func randSuffix() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Install extracts zipBytes and swaps the result into AddOns\TradeDistrict. The old folder is
// renamed to a backup first and put back if anything fails. Only AddOns\TradeDistrict and
// temporary TradeDistrict.* folders next to it are ever touched.
func (u *Updater) Install(zipBytes []byte) (err error) {
	rename := u.rename
	if rename == nil {
		rename = os.Rename
	}
	target := filepath.Join(u.AddOnsDir, Folder)
	u.cleanupStale(rename)
	staging := filepath.Join(u.AddOnsDir, Folder+".td-staging-"+randSuffix())
	backup := filepath.Join(u.AddOnsDir, Folder+".td-backup-"+randSuffix())

	if err := os.Mkdir(staging, 0o755); err != nil {
		return fmt.Errorf("prepare addon install: %w", err)
	}
	defer os.RemoveAll(staging)
	if err := Extract(zipBytes, staging); err != nil {
		return err
	}

	hadOld := false
	if _, statErr := os.Lstat(target); statErr == nil {
		if err := rename(target, backup); err != nil {
			return fmt.Errorf("move old addon aside (is WoW running?): %w", err)
		}
		hadOld = true
	}
	if err := rename(filepath.Join(staging, Folder), target); err != nil {
		if hadOld {
			if rerr := rename(backup, target); rerr != nil {
				return fmt.Errorf("install addon: %v; restoring the old addon also failed: %v (it is in %s)", err, rerr, backup)
			}
		}
		return fmt.Errorf("install addon: %w", err)
	}
	if hadOld {
		os.RemoveAll(backup)
	}
	return nil
}

// cleanupStale removes leftovers of an interrupted install. A backup is put back if the addon
// folder itself is missing.
func (u *Updater) cleanupStale(rename func(string, string) error) {
	target := filepath.Join(u.AddOnsDir, Folder)
	staging, _ := filepath.Glob(filepath.Join(u.AddOnsDir, Folder+".td-staging-*"))
	for _, s := range staging {
		os.RemoveAll(s)
	}
	backups, _ := filepath.Glob(filepath.Join(u.AddOnsDir, Folder+".td-backup-*"))
	for _, b := range backups {
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			if rename(b, target) == nil {
				continue
			}
		}
		os.RemoveAll(b)
	}
}
