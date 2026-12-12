// Package config loads and saves the client's settings in %APPDATA%\TradeDistrict\config.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tradedistrict/client/internal/fsutil"
)

const (
	DefaultAPIBase  = "https://tradedistrict.app"
	DefaultHouse    = 110
	DefaultInterval = 60
	MinInterval     = 15
)

// Config is the persisted client state. Unknown or missing fields keep their defaults.
type Config struct {
	WowDir                string `json:"wowDir"`
	House                 int    `json:"house"`
	APIBase               string `json:"apiBase"`
	IntervalMinutes       int    `json:"intervalMinutes"`
	AutoUpdateAddon       bool   `json:"autoUpdateAddon"`
	InstalledAddonVersion string `json:"installedAddonVersion"`

	// Bookkeeping for the conditional data download.
	DataETag  string `json:"dataETag,omitempty"`
	ETagHouse int    `json:"dataETagHouse,omitempty"`
}

// Defaults returns a config with every default filled in.
func Defaults() Config {
	return Config{
		House:           DefaultHouse,
		APIBase:         DefaultAPIBase,
		IntervalMinutes: DefaultInterval,
		AutoUpdateAddon: true,
	}
}

// Dir is %APPDATA%\TradeDistrict (or the platform's user config dir elsewhere).
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "TradeDistrict"), nil
}

// Load reads path; a missing file gives the defaults.
func Load(path string) (Config, error) {
	c := Defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return Defaults(), fmt.Errorf("config.json is not valid JSON: %w", err)
	}
	c.Normalize()
	return c, nil
}

// Normalize replaces out-of-range values with defaults.
func (c *Config) Normalize() {
	if c.House <= 0 {
		c.House = DefaultHouse
	}
	c.APIBase = strings.TrimRight(strings.TrimSpace(c.APIBase), "/")
	if c.APIBase == "" {
		c.APIBase = DefaultAPIBase
	}
	if c.IntervalMinutes <= 0 {
		c.IntervalMinutes = DefaultInterval
	}
	if c.IntervalMinutes < MinInterval {
		c.IntervalMinutes = MinInterval
	}
}

// Save writes the config atomically, creating the folder if needed.
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(path, append(data, '\n'))
}
