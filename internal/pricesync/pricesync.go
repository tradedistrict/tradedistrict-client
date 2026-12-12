// Package pricesync downloads the price data file and writes the TradeDistrict_Data addon.
package pricesync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tradedistrict/client/internal/fsutil"
)

// DataFolder is the addon folder the client owns inside Interface\AddOns.
const DataFolder = "TradeDistrict_Data"

// TOC is the exact .toc file from docs/ADDON_PLATFORM.md.
const TOC = "## Interface: 16001\n" +
	"## Title: Trade District Data\n" +
	"## Notes: Prices from tradedistrict.app, kept up to date by the Trade District client.\n" +
	"## Author: Trade District\n" +
	"## Version: 1\n" +
	"Data.lua\n"

const (
	header     = "-- Trade District price data"
	assignment = "TradeDistrictData = {"
	maxBody    = 64 << 20
)

// ErrInvalidBody means the server answered 200 with something that is not the data file.
var ErrInvalidBody = errors.New("the server sent something that is not a Trade District data file")

// HTTPError is a non-200/304 answer.
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf("server answered %d: %s", e.Status, e.Msg)
	}
	return fmt.Sprintf("server answered %d", e.Status)
}

// Temporary reports whether retrying may help.
func (e *HTTPError) Temporary() bool {
	return e.Status >= 500 || e.Status == http.StatusTooManyRequests
}

// Result describes one sync.
type Result struct {
	Changed bool   // a new Data.lua was written
	ETag    string // ETag to send next time
	Bytes   int
}

// Syncer downloads data.lua for one house into one AddOns folder.
type Syncer struct {
	Client    *http.Client
	APIBase   string
	House     int
	AddOnsDir string
	UserAgent string
}

// DataURL is {apiBase}/api/addon/data.lua?house=<id>.
func DataURL(apiBase string, house int) string {
	return strings.TrimRight(apiBase, "/") + "/api/addon/data.lua?house=" + url.QueryEscape(strconv.Itoa(house))
}

// Validate checks that body is a complete data file: the expected header or assignment at the
// start (after an optional BOM and comment lines), the table assignment, and a closing brace.
func Validate(body []byte) error {
	b := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	b = bytes.TrimSpace(b)
	if !bytes.HasPrefix(b, []byte(header)) && !bytes.HasPrefix(b, []byte(assignment)) {
		return ErrInvalidBody
	}
	// Every line before the assignment must be a Lua comment.
	idx := bytes.Index(b, []byte("\n"+assignment))
	if !bytes.HasPrefix(b, []byte(assignment)) {
		if idx < 0 {
			return ErrInvalidBody
		}
		for _, line := range bytes.Split(b[:idx], []byte("\n")) {
			if l := bytes.TrimSpace(line); len(l) > 0 && !bytes.HasPrefix(l, []byte("--")) {
				return ErrInvalidBody
			}
		}
	}
	if !bytes.HasSuffix(b, []byte("}")) {
		return fmt.Errorf("%w (the file is cut off)", ErrInvalidBody)
	}
	if bytes.Contains(bytes.ToLower(b[:min(len(b), 2048)]), []byte("<html")) {
		return ErrInvalidBody
	}
	return nil
}

// Paths returns the data addon folder, its .toc and its Data.lua.
func Paths(addOnsDir string) (dir, toc, data string) {
	dir = filepath.Join(addOnsDir, DataFolder)
	return dir, filepath.Join(dir, DataFolder+".toc"), filepath.Join(dir, "Data.lua")
}

// Sync downloads the data file once. etag is the last ETag; it is only sent when Data.lua exists.
func (s *Syncer) Sync(ctx context.Context, etag string) (Result, error) {
	dir, tocPath, dataPath := Paths(s.AddOnsDir)
	if _, err := os.Stat(dataPath); err != nil {
		etag = ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, DataURL(s.APIBase, s.House), nil)
	if err != nil {
		return Result{}, err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if s.UserAgent != "" {
		req.Header.Set("User-Agent", s.UserAgent)
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotModified:
		return Result{ETag: etag}, nil
	case http.StatusOK:
	default:
		return Result{}, &HTTPError{Status: resp.StatusCode, Msg: errorMessage(resp.Body)}
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		if mt, _, _ := mime.ParseMediaType(ct); mt == "text/html" || mt == "application/json" {
			return Result{}, fmt.Errorf("%w (content type %s)", ErrInvalidBody, mt)
		}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return Result{}, fmt.Errorf("download cut off: %w", err)
	}
	if len(body) > maxBody {
		return Result{}, errors.New("data file is too large")
	}
	if err := Validate(body); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, err
	}
	if err := fsutil.WriteIfChanged(tocPath, []byte(TOC)); err != nil {
		return Result{}, err
	}
	if err := fsutil.WriteAtomic(dataPath, body); err != nil {
		return Result{}, err
	}
	return Result{Changed: true, ETag: resp.Header.Get("ETag"), Bytes: len(body)}, nil
}

func errorMessage(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, 4096))
	s := string(b)
	if i := strings.Index(s, `"error"`); i >= 0 {
		s = s[i+len(`"error"`):]
		s = strings.TrimLeft(s, ` :`)
		if strings.HasPrefix(s, `"`) {
			if j := strings.Index(s[1:], `"`); j >= 0 {
				return s[1 : j+1]
			}
		}
	}
	return ""
}

// Retryable reports whether err is worth retrying (network trouble or a 5xx/429 answer).
func Retryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Temporary()
	}
	if errors.Is(err, ErrInvalidBody) {
		return false
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return false
	}
	return true
}

// Backoff is the wait before each retry.
var Backoff = []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute}

// SyncWithRetry calls Sync and retries retryable errors after each delay in backoff.
func (s *Syncer) SyncWithRetry(ctx context.Context, etag string, backoff []time.Duration, logf func(string, ...any)) (Result, error) {
	for attempt := 0; ; attempt++ {
		res, err := s.Sync(ctx, etag)
		if err == nil || !Retryable(err) || attempt >= len(backoff) {
			return res, err
		}
		if logf != nil {
			logf("price sync failed (%v); retrying in %s", err, backoff[attempt])
		}
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-time.After(backoff[attempt]):
		}
	}
}
