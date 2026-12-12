// Package wow finds and validates the WoW Forever game folder (the "_forever_" folder).
package wow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FlavorDir is the folder of the Forever client inside a World of Warcraft install.
const FlavorDir = "_forever_"

// ErrNotWowDir is returned when a folder has no Interface folder.
var ErrNotWowDir = errors.New("this folder has no Interface folder; pick the _forever_ folder inside World of Warcraft")

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Check reports whether dir looks like the _forever_ folder, without changing anything:
// it must contain Interface\AddOns, or at least Interface (AddOns is then created on first use).
func Check(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("no WoW folder set")
	}
	if !isDir(dir) {
		return fmt.Errorf("folder not found: %s", dir)
	}
	if !isDir(filepath.Join(dir, "Interface")) {
		return ErrNotWowDir
	}
	return nil
}

// AddOnsDir validates dir and returns its Interface\AddOns folder, creating AddOns if Interface exists.
func AddOnsDir(dir string) (string, error) {
	if err := Check(dir); err != nil {
		return "", err
	}
	addons := filepath.Join(dir, "Interface", "AddOns")
	if !isDir(addons) {
		if err := os.Mkdir(addons, 0o755); err != nil {
			return "", fmt.Errorf("create AddOns folder: %w", err)
		}
	}
	return addons, nil
}

// Normalize maps a few common mistakes to the _forever_ folder: picking the World of Warcraft
// folder itself, or a folder inside _forever_ such as Interface or Interface\AddOns.
func Normalize(dir string) string {
	dir = filepath.Clean(strings.Trim(strings.TrimSpace(dir), `"`))
	if Check(dir) == nil {
		return dir
	}
	if sub := filepath.Join(dir, FlavorDir); Check(sub) == nil {
		return sub
	}
	base := strings.ToLower(filepath.Base(dir))
	if base == "addons" {
		dir = filepath.Dir(dir)
		base = strings.ToLower(filepath.Base(dir))
	}
	if base == "interface" {
		if parent := filepath.Dir(dir); Check(parent) == nil {
			return parent
		}
	}
	return dir
}

// Detect returns the first candidate that passes Check, or "".
func Detect(candidates []string) string {
	seen := map[string]bool{}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		c = filepath.Clean(c)
		if seen[strings.ToLower(c)] {
			continue
		}
		seen[strings.ToLower(c)] = true
		if Check(c) == nil {
			return c
		}
	}
	return ""
}

// FromInstallPath turns a Blizzard install path (the World of Warcraft folder, or one of its
// flavor folders such as _retail_) into the _forever_ folder path.
func FromInstallPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if strings.HasPrefix(filepath.Base(p), "_") && strings.HasSuffix(filepath.Base(p), "_") {
		p = filepath.Dir(p)
	}
	return filepath.Join(p, FlavorDir)
}

// Candidates lists the places to look, best first: Blizzard's registry entries, then common paths.
func Candidates() []string {
	var out []string
	for _, p := range registryInstallPaths() {
		out = append(out, FromInstallPath(p))
	}
	out = append(out,
		`C:\Program Files (x86)\World of Warcraft\`+FlavorDir,
		`C:\Program Files\World of Warcraft\`+FlavorDir,
	)
	for d := 'C'; d <= 'Z'; d++ {
		root := string(d) + `:\`
		if _, err := os.Stat(root); err != nil {
			continue
		}
		out = append(out,
			root+`World of Warcraft\`+FlavorDir,
			root+`Games\World of Warcraft\`+FlavorDir,
			root+`Program Files (x86)\World of Warcraft\`+FlavorDir,
			root+`Program Files\World of Warcraft\`+FlavorDir,
			root+`Blizzard\World of Warcraft\`+FlavorDir,
		)
	}
	return out
}
