// Package settings serves the local settings page on http://127.0.0.1:<free port>.
package settings

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tradedistrict/client/internal/app"
	"tradedistrict/client/internal/config"
	"tradedistrict/client/internal/wow"
)

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Parse(pageHTML))

// House is one entry of GET /api/addon/houses.
type House struct {
	ID        int    `json:"id"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
}

// FallbackHouses is used when the houses endpoint cannot be reached.
var FallbackHouses = []House{{ID: config.DefaultHouse, Label: "PvP Alliance", Available: true}}

// FetchHouses gets the auction house list, falling back to house 110.
func FetchHouses(ctx context.Context, client *http.Client, apiBase string) ([]House, bool) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiBase, "/")+"/api/addon/houses", nil)
	if err != nil {
		return FallbackHouses, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return FallbackHouses, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return FallbackHouses, false
	}
	var hs []House
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&hs); err != nil || len(hs) == 0 {
		return FallbackHouses, false
	}
	return hs, true
}

// Server is the settings web server.
type Server struct {
	App      *app.App
	token    string
	addr     string
	srv      *http.Server
	Detected func() string // detection used by the "Find it for me" button
}

// Start listens on a free loopback port.
func Start(a *app.App) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 16)
	rand.Read(b)
	s := &Server{App: a, token: hex.EncodeToString(b), addr: ln.Addr().String()}
	s.Detected = func() string { return wow.Detect(a.Candidates()) }
	s.srv = &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go s.srv.Serve(ln)
	return s, nil
}

// URL is the address to open in the browser; it carries the session key.
func (s *Server) URL() string { return "http://" + s.addr + "/?key=" + s.token }

// Close stops the server.
func (s *Server) Close() error { return s.srv.Close() }

// NewForTest builds a server without listening.
func NewForTest(a *app.App, addr, token string) *Server {
	s := &Server{App: a, token: token, addr: addr}
	s.Detected = func() string { return wow.Detect(a.Candidates()) }
	return s
}

const cookieName = "td_key"

// authorized checks the Host header (against DNS rebinding) and the session key
// (URL on first open, then a cookie; POSTs also carry it as a form field).
func (s *Server) authorized(w http.ResponseWriter, r *http.Request) bool {
	if r.Host != s.addr {
		return false
	}
	eq := func(v string) bool { return subtle.ConstantTimeCompare([]byte(v), []byte(s.token)) == 1 }
	if r.Method == http.MethodPost {
		return eq(r.PostFormValue("key"))
	}
	if eq(r.URL.Query().Get("key")) {
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		return true
	}
	c, err := r.Cookie(cookieName)
	return err == nil && eq(c.Value)
}

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.show)
	mux.HandleFunc("POST /save", s.save)
	mux.HandleFunc("POST /sync", s.sync)
	mux.HandleFunc("POST /detect", s.detect)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		if !s.authorized(w, r) {
			http.Error(w, "Open the settings from the Trade District tray icon.", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Interval is one choice in the "Sync every" list.
type Interval struct {
	Min   int
	Label string
}

var intervals = []Interval{{15, "15 minutes"}, {30, "30 minutes"}, {60, "Hour"}, {120, "2 hours"}, {240, "4 hours"}}

type viewData struct {
	Key        string
	Cfg        config.Config
	Status     app.Status
	Summary    string
	Houses     []House
	HousesLive bool
	Intervals  []Interval
	WowOK      bool
	WowProblem string
	Notice     string
	Error      string
	LogPath    string
	Version    string
	FormWowDir string
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, notice, errMsg, formWow string) {
	cfg := s.App.Config()
	houses, live := FetchHouses(r.Context(), http.DefaultClient, cfg.APIBase)
	found := false
	for _, h := range houses {
		found = found || h.ID == cfg.House
	}
	if !found {
		houses = append(houses, House{ID: cfg.House, Label: "House " + strconv.Itoa(cfg.House)})
	}
	v := viewData{
		Key: s.token, Cfg: cfg, Status: s.App.Status(), Houses: houses, HousesLive: live,
		Intervals: intervals, Notice: notice, Error: errMsg,
		LogPath: s.App.LogPath, Version: s.App.Version, FormWowDir: cfg.WowDir,
	}
	if formWow != "" {
		v.FormWowDir = formWow
	}
	v.Summary = v.Status.Summary()
	if err := wow.Check(cfg.WowDir); err != nil {
		v.WowProblem = err.Error()
	} else {
		v.WowOK = true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page.Execute(w, v)
}

func (s *Server) show(w http.ResponseWriter, r *http.Request) {
	notice := map[string]string{
		"saved":   "Settings saved. Syncing now.",
		"syncing": "Syncing now. Reload this page in a moment to see the result.",
	}[r.URL.Query().Get("done")]
	s.render(w, r, notice, "", "")
}

func (s *Server) redirect(w http.ResponseWriter, r *http.Request, done string) {
	http.Redirect(w, r, "/?done="+done, http.StatusSeeOther)
}

func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	dirIn := strings.TrimSpace(r.PostFormValue("wowDir"))
	dir := ""
	if dirIn != "" {
		dir = wow.Normalize(dirIn)
		if err := wow.Check(dir); err != nil {
			s.render(w, r, "", err.Error(), dirIn)
			return
		}
	}
	house, err := strconv.Atoi(r.PostFormValue("house"))
	if err != nil || house <= 0 {
		house = config.DefaultHouse
	}
	interval, _ := strconv.Atoi(r.PostFormValue("interval"))
	auto := r.PostFormValue("autoUpdate") == "on"
	if err := s.App.UpdateConfig(func(c *config.Config) {
		c.WowDir, c.House, c.IntervalMinutes, c.AutoUpdateAddon = dir, house, interval, auto
	}); err != nil {
		s.render(w, r, "", "Could not save settings: "+err.Error(), dirIn)
		return
	}
	s.App.SyncNow()
	s.redirect(w, r, "saved")
}

func (s *Server) sync(w http.ResponseWriter, r *http.Request) {
	s.App.SyncNow()
	s.redirect(w, r, "syncing")
}

func (s *Server) detect(w http.ResponseWriter, r *http.Request) {
	found := s.Detected()
	if found == "" {
		s.render(w, r, "", "Could not find the WoW Forever folder. Paste its path (the _forever_ folder) below.", "")
		return
	}
	s.render(w, r, "Found "+found+". Press save to use it.", "", found)
}
