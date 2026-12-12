// Command tradedistrict is the Trade District tray client: it keeps the TradeDistrict addon and
// its price data (Interface\AddOns\TradeDistrict_Data) up to date from tradedistrict.app.
package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/systray"

	"tradedistrict/client/internal/app"
	"tradedistrict/client/internal/config"
	"tradedistrict/client/internal/logx"
	"tradedistrict/client/internal/settings"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

//go:embed assets/icon.ico
var iconICO []byte

func main() {
	dir, err := config.Dir()
	if err != nil {
		fatal("Cannot find the AppData folder: " + err.Error())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fatal("Cannot create " + dir + ": " + err.Error())
	}
	var out io.Writer = os.Stderr
	if lf, err := logx.Open(app.LogPath(dir), logx.MaxSize); err == nil {
		defer lf.Close()
		out = lf
	}
	logger := log.New(out, "", log.LstdFlags)

	release, ok := singleInstance()
	if !ok {
		logger.Print("another Trade District client is already running")
		return
	}
	defer release()

	cfgPath := filepath.Join(dir, "config.json")
	firstRun := app.FirstRun(cfgPath)
	a := app.New(cfgPath, version, logger)
	a.LogPath = app.LogPath(dir)
	logger.Printf("Trade District client %s starting (config %s)", version, cfgPath)
	if firstRun {
		if err := config.Save(cfgPath, a.Config()); err != nil {
			logger.Printf("save config: %v", err)
		}
	}

	srv, err := settings.Start(a)
	if err != nil {
		logger.Printf("settings server: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	systray.Run(func() { onReady(ctx, a, srv, firstRun) }, func() {
		cancel()
		if srv != nil {
			srv.Close()
		}
		logger.Print("quit")
	})
}

func onReady(ctx context.Context, a *app.App, srv *settings.Server, firstRun bool) {
	systray.SetIcon(iconICO)
	systray.SetTitle("Trade District")
	systray.SetTooltip("Trade District")

	mStatus := systray.AddMenuItem("Prices not synced yet", "")
	mStatus.Disable()
	mAddon := systray.AddMenuItem("", "")
	mAddon.Disable()
	mAddon.Hide()
	systray.AddSeparator()
	mSync := systray.AddMenuItem("Sync now", "Download the latest prices now")
	mSettings := systray.AddMenuItem("Open settings", "Open the settings page in your browser")
	mSite := systray.AddMenuItem("Open tradedistrict.app", "")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Stop the Trade District client")

	a.OnChange(func(s app.Status) {
		sum := s.Summary()
		mStatus.SetTitle(truncate(sum, 80))
		// Windows limits tray tooltips to 127 characters.
		systray.SetTooltip(truncate("Trade District\n"+sum, 120))
		switch {
		case s.AddonError != "":
			mAddon.SetTitle(truncate("Addon update failed: "+s.AddonError, 80))
			mAddon.Show()
		case s.AddonMessage != "":
			mAddon.SetTitle(truncate(s.AddonMessage, 80))
			mAddon.Show()
		default:
			mAddon.Hide()
		}
	})

	openSettings := func() {
		if srv == nil {
			a.Log.Print("settings server is not running")
			return
		}
		if err := openBrowser(srv.URL()); err != nil {
			a.Log.Printf("open browser: %v", err)
		}
	}

	go a.Run(ctx)
	if firstRun {
		go func() {
			a.EnsureWowDir()
			openSettings()
		}()
	}

	go func() {
		for {
			select {
			case <-mSync.ClickedCh:
				a.SyncNow()
			case <-mSettings.ClickedCh:
				openSettings()
			case <-mSite.ClickedCh:
				openBrowser(siteURL(a.Config().APIBase))
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

func siteURL(apiBase string) string {
	if strings.HasPrefix(apiBase, "http://") || strings.HasPrefix(apiBase, "https://") {
		return apiBase
	}
	return config.DefaultAPIBase
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func fatal(msg string) {
	showError(fmt.Sprintf("Trade District could not start.\n\n%s", msg))
	os.Exit(1)
}
