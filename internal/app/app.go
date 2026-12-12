// Package app ties config, price sync and addon updates together and runs the hourly loop.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tradedistrict/client/internal/addon"
	"tradedistrict/client/internal/config"
	"tradedistrict/client/internal/pricesync"
	"tradedistrict/client/internal/wow"
)

// Status is what the tray and settings page show.
type Status struct {
	Syncing        bool
	LastSync       time.Time // last successful price check (new data or up to date)
	LastChange     time.Time // last time a new Data.lua was written
	PriceError     string
	AddonError     string
	AddonMessage   string
	ErrorAt        time.Time
	ClientOutdated bool
}

// Summary is the one-line status for the tray, e.g. "Prices synced 5:05 PM".
func (s Status) Summary() string {
	switch {
	case s.Syncing:
		return "Syncing prices…"
	case s.PriceError != "":
		return "Sync failed: " + s.PriceError
	case !s.LastSync.IsZero():
		return "Prices synced " + s.LastSync.Format("3:04 PM")
	default:
		return "Prices not synced yet"
	}
}

// App owns the config and the sync loop.
type App struct {
	Version string
	Log     *log.Logger
	HTTP    *http.Client
	// Candidates returns folders to try when no WoW folder is set (wow.Candidates by default).
	Candidates func() []string
	// Backoff overrides pricesync.Backoff (tests).
	Backoff []time.Duration
	// LogPath is shown on the settings page.
	LogPath string

	cfgPath  string
	mu       sync.Mutex
	cfg      config.Config
	status   Status
	syncMu   sync.Mutex
	trigger  chan struct{}
	onChange []func(Status)
}

// New loads the config at cfgPath. A broken config file is logged and replaced by defaults.
func New(cfgPath, version string, logger *log.Logger) *App {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		logger.Printf("config: %v (using defaults)", err)
	}
	return &App{
		Version:    version,
		Log:        logger,
		HTTP:       &http.Client{Timeout: 3 * time.Minute},
		Candidates: wow.Candidates,
		cfgPath:    cfgPath,
		cfg:        cfg,
		trigger:    make(chan struct{}, 1),
	}
}

// ConfigPath is the config.json location.
func (a *App) ConfigPath() string { return a.cfgPath }

// Config returns a copy of the current config.
func (a *App) Config() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// UpdateConfig applies fn, normalizes and saves. It wakes the loop so a new interval or house
// takes effect right away.
func (a *App) UpdateConfig(fn func(*config.Config)) error {
	a.mu.Lock()
	c := a.cfg
	fn(&c)
	c.Normalize()
	if c.House != a.cfg.House {
		c.DataETag, c.ETagHouse = "", 0
	}
	a.cfg = c
	a.mu.Unlock()
	return config.Save(a.cfgPath, c)
}

// Status returns the current status.
func (a *App) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status
}

// OnChange registers a callback run (in its own goroutine-safe way) after every status change.
func (a *App) OnChange(fn func(Status)) {
	a.mu.Lock()
	a.onChange = append(a.onChange, fn)
	a.mu.Unlock()
}

func (a *App) setStatus(fn func(*Status)) {
	a.mu.Lock()
	fn(&a.status)
	s := a.status
	cbs := append([]func(Status){}, a.onChange...)
	a.mu.Unlock()
	for _, cb := range cbs {
		cb(s)
	}
}

// SyncNow asks the loop to sync as soon as possible.
func (a *App) SyncNow() {
	select {
	case a.trigger <- struct{}{}:
	default:
	}
}

// Run syncs now and then every IntervalMinutes until ctx ends.
func (a *App) Run(ctx context.Context) {
	for {
		a.SyncOnce(ctx)
		wait := time.Duration(a.Config().IntervalMinutes) * time.Minute
		select {
		case <-ctx.Done():
			return
		case <-a.trigger:
		case <-time.After(wait):
		}
	}
}

// EnsureWowDir returns the configured WoW folder, detecting and saving one if none is set.
func (a *App) EnsureWowDir() string {
	cfg := a.Config()
	if cfg.WowDir != "" {
		return cfg.WowDir
	}
	found := wow.Detect(a.Candidates())
	if found != "" {
		a.Log.Printf("found WoW folder %s", found)
		if err := a.UpdateConfig(func(c *config.Config) { c.WowDir = found }); err != nil {
			a.Log.Printf("save config: %v", err)
		}
	}
	return found
}

// SyncOnce runs one price sync and (if enabled) one addon update check.
func (a *App) SyncOnce(ctx context.Context) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.setStatus(func(s *Status) { s.Syncing = true })

	priceErr, addonErr, addonMsg, outdated := a.syncOnce(ctx)

	a.setStatus(func(s *Status) {
		s.Syncing = false
		s.ClientOutdated = outdated
		if priceErr != nil {
			s.PriceError = priceErr.Error()
			s.ErrorAt = time.Now()
		} else {
			s.PriceError = ""
			s.LastSync = time.Now()
		}
		if addonErr != nil {
			s.AddonError = addonErr.Error()
		} else {
			s.AddonError = ""
		}
		if addonMsg != "" {
			s.AddonMessage = addonMsg
		}
	})
}

func (a *App) syncOnce(ctx context.Context) (priceErr, addonErr error, addonMsg string, outdated bool) {
	dir := a.EnsureWowDir()
	if dir == "" {
		return errors.New("WoW folder not found; set it in settings"), nil, "", false
	}
	addOns, err := wow.AddOnsDir(dir)
	if err != nil {
		return err, nil, "", false
	}
	cfg := a.Config()
	ua := "TradeDistrictClient/" + a.Version

	etag := cfg.DataETag
	if cfg.ETagHouse != cfg.House {
		etag = ""
	}
	s := &pricesync.Syncer{Client: a.HTTP, APIBase: cfg.APIBase, House: cfg.House, AddOnsDir: addOns, UserAgent: ua}
	backoff := a.Backoff
	if backoff == nil {
		backoff = pricesync.Backoff
	}
	res, err := s.SyncWithRetry(ctx, etag, backoff, a.Log.Printf)
	if err != nil {
		a.Log.Printf("price sync failed: %v", err)
		priceErr = err
	} else {
		if res.Changed {
			a.Log.Printf("wrote new price data (%d bytes, house %d)", res.Bytes, cfg.House)
			a.setStatus(func(st *Status) { st.LastChange = time.Now() })
		} else {
			a.Log.Printf("prices up to date (house %d)", cfg.House)
		}
		if res.ETag != cfg.DataETag || cfg.ETagHouse != cfg.House {
			house := cfg.House
			if err := a.UpdateConfig(func(c *config.Config) {
				if c.House == house {
					c.DataETag, c.ETagHouse = res.ETag, house
				}
			}); err != nil {
				a.Log.Printf("save config: %v", err)
			}
		}
	}

	if !cfg.AutoUpdateAddon {
		return priceErr, nil, "", false
	}
	u := &addon.Updater{Client: a.HTTP, APIBase: cfg.APIBase, AddOnsDir: addOns, UserAgent: ua}
	m, err := u.FetchManifest(ctx)
	if err != nil {
		a.Log.Printf("addon update check failed: %v", err)
		return priceErr, err, "", false
	}
	outdated = m.DataFormat > addon.SupportedDataFormat
	if outdated {
		a.Log.Printf("server data format %d is newer than this client supports (%d)", m.DataFormat, addon.SupportedDataFormat)
	}
	v, changed, err := u.Update(ctx, m, cfg.InstalledAddonVersion)
	if err != nil {
		a.Log.Printf("addon update failed: %v", err)
		return priceErr, err, "", outdated
	}
	if changed {
		a.Log.Printf("installed Trade District addon %s", v)
		addonMsg = fmt.Sprintf("Installed addon %s; type /reload in game to load it", v)
		if err := a.UpdateConfig(func(c *config.Config) { c.InstalledAddonVersion = v }); err != nil {
			a.Log.Printf("save config: %v", err)
		}
	}
	return priceErr, nil, addonMsg, outdated
}

// LogPath is the client.log path inside the config folder.
func LogPath(cfgDir string) string { return filepath.Join(cfgDir, "client.log") }

// FirstRun reports whether config.json does not exist yet.
func FirstRun(cfgPath string) bool {
	_, err := os.Stat(cfgPath)
	return errors.Is(err, os.ErrNotExist)
}
