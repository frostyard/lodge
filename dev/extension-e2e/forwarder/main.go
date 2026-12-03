// Command forwarder is the logging forwarder of the browser-extension
// checks (docs/plans/0002-browser-extension.md in frostyard/frostmarks,
// P1-S1). It is an HTTP proxy: the browsers are started with it as their
// proxy, so every request they make to lodge through it arrives in
// absolute form with its Host header and its Origin as the browser sent
// them. It forwards the request unchanged, records the method, the path,
// the Host, the Origin, Sec-Fetch-Site, and lodge's status as one JSON
// line, and passes lodge's answer back.
//
// It rewrites no header: the address the extension talks to is the
// address lodge listens on, so lodge's Host, Origin and consent checks see
// exactly what a browser sends.
//
//	go run ./dev/extension-e2e/forwarder --listen 127.0.0.1:8608 --log forwarder.jsonl
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"
)

// entry is one request the browsers made through the forwarder.
//
// Time is fixed-width (9 fractional digits) and TimeNS is the same instant
// in Unix nanoseconds as a decimal string, so the runner orders and windows
// requests exactly: 1.8e18 does not survive a JSON number's float64.
type entry struct {
	Time         string `json:"time"`
	TimeNS       string `json:"time_ns"`
	Target       string `json:"target"`
	Method       string `json:"method"`
	Path         string `json:"path"`
	Host         string `json:"host"`
	Origin       string `json:"origin,omitempty"`
	SecFetchSite string `json:"sec_fetch_site,omitempty"`
	Status       int    `json:"status"`
	Error        string `json:"error,omitempty"`
}

// logger appends entries to the log file as JSON lines.
type logger struct {
	mu  sync.Mutex
	f   *os.File
	enc *json.Encoder
}

func newLogger(path string) (*logger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open the log: %w", err)
	}
	enc := json.NewEncoder(f)
	return &logger{f: f, enc: enc}, nil
}

func (l *logger) write(e entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.enc.Encode(e)
}

func (l *logger) close() error { return l.f.Close() }

// transport forwards without following a redirect, so lodge's answer is
// what the log and the browser see.
var transport = &http.Transport{
	Proxy: nil,
	// The checks are on loopback, and these are the answers the test
	// reads; nothing is pooled across a stale connection.
	DisableKeepAlives: true,
}

func newHandler(log *logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UTC()
		e := entry{
			Time:         now.Format("2006-01-02T15:04:05.000000000Z07:00"),
			TimeNS:       strconv.FormatInt(now.UnixNano(), 10),
			Method:       r.Method,
			Host:         r.Host,
			Origin:       r.Header.Get("Origin"),
			SecFetchSite: r.Header.Get("Sec-Fetch-Site"),
		}
		if !r.URL.IsAbs() {
			e.Error = "not an absolute-form request: the browser is not using the forwarder as its proxy"
			log.write(e)
			http.Error(w, e.Error, http.StatusBadRequest)
			return
		}
		e.Target = r.URL.Host
		e.Path = r.URL.RequestURI()

		out := r.Clone(r.Context())
		out.RequestURI = ""
		out.URL = &url.URL{Scheme: r.URL.Scheme, Host: r.URL.Host, Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery}
		out.Host = r.Host
		resp, err := transport.RoundTrip(out)
		if err != nil {
			e.Error = err.Error()
			log.write(e)
			http.Error(w, "the forwarder could not reach lodge", http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		e.Status = resp.StatusCode
		log.write(e)

		for k, vs := range resp.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(w, resp.Body); err != nil {
			slog.Debug("copy lodge's answer", "err", err)
		}
	})
}

func main() {
	listen := flag.String("listen", "127.0.0.1:8608", "the address the forwarder listens on, as the browsers' proxy")
	logPath := flag.String("log", "forwarder.jsonl", "the JSON-lines file to write each request to")
	flag.Parse()

	log, err := newLogger(*logPath)
	if err != nil {
		slog.Error("extension-e2e forwarder", "err", err)
		os.Exit(1)
	}
	srv := &http.Server{Addr: *listen, Handler: newHandler(log), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.close()
		slog.Error("extension-e2e forwarder", "err", err)
		os.Exit(1)
	}
	if err := log.close(); err != nil {
		slog.Error("close the log", "err", err)
	}
}
