package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed roots.pem
var roots []byte

const endpoint = "https://api.track.toggl.com/api/v9"

type Config struct {
	Token       string
	Workspace   int64
	Project     int64
	Description string
	User        int64
}
type Entry struct {
	ID          int64     `json:"id,omitempty"`
	Start       time.Time `json:"start"`
	Duration    int64     `json:"duration"`
	Description string    `json:"description"`
	Workspace   int64     `json:"workspace_id"`
	Project     int64     `json:"project_id,omitempty"`
	Created     string    `json:"created_with"`
}
type Item struct {
	Record    Entry
	Uncertain bool
	Recovered bool
	User      int64
}
type API struct {
	client *http.Client
	base   string
	token  string
}

func api(token string) *API {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(roots) {
		panic("missing CA bundle")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, IdleConnTimeout: 15 * time.Second}
	return &API{&http.Client{Timeout: 18 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, endpoint, token}
}
func save(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func load(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 8192)).Decode(v)
}
func (a *API) request(method, path string, data []byte, out any) (bool, error) {
	req, err := http.NewRequest(method, a.base+path, bytes.NewReader(data))
	if err != nil {
		return false, err
	}
	req.SetBasicAuth(a.token, "api_token")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "KindleToggl/0.2")
	var connected atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }}
	r, err := a.client.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if err != nil {
		return connected.Load(), errors.New("Check Wi-Fi / clock")
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return r.StatusCode >= 500 || r.StatusCode == 408, fmt.Errorf("Toggl HTTP %d", r.StatusCode)
	}
	if method == "DELETE" && (r.StatusCode == 200 || r.StatusCode == 204) {
		return true, nil
	}
	if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(out) != nil {
		return true, errors.New("Bad reply")
	}
	return true, nil
}
func same(a, b Entry) bool {
	return a.Start.Equal(b.Start) && a.Duration == b.Duration && a.Workspace == b.Workspace && a.Project == b.Project && a.Description == b.Description && b.ID > 0
}
func (a *API) upload(path string, c Config) error {
	entriesMu.Lock()
	defer entriesMu.Unlock()
	if !exists(path) {
		return nil
	}
	if strings.HasSuffix(path, ".remove") {
		return a.removeRemote(path, c)
	}
	var q Item
	defer changes.Add(1)
	if load(path, &q) != nil {
		return errors.New("Check queue file")
	}
	e := q.Record
	if !owner(q, c) {
		return errors.New("Check account")
	}
	if e.ID > 0 {
		return archive(path, q, e.ID, q.Recovered)
	}
	if e.Duration < 1 || e.Start.Year() < 2020 || e.Start.Year() > 2099 || e.ID != 0 {
		return errors.New("Check entry / clock")
	}
	if q.Uncertain {
		v := url.Values{"start_date": {e.Start.Add(-time.Minute).Format(time.RFC3339)}, "end_date": {e.Start.Add(time.Duration(e.Duration)*time.Second + time.Minute).Format(time.RFC3339)}}
		var candidates []Entry
		if _, err := a.request("GET", "/me/time_entries?"+v.Encode(), nil, &candidates); err != nil {
			return err
		}
		for _, x := range candidates {
			if same(e, x) {
				return archive(path, q, x.ID, true)
			}
		}
		// Never replay an ambiguous POST just because a read returned no results.
		return errReview
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	q.Uncertain = true
	if err = save(path, q); err != nil {
		return err
	}
	var answer Entry
	maybe, err := a.request("POST", fmt.Sprintf("/workspaces/%d/time_entries", c.Workspace), data, &answer)
	if err != nil {
		if !maybe {
			q.Uncertain = false
			if save(path, q) != nil {
				return errors.New("Check storage")
			}
		}
		return err
	}
	if !same(e, answer) {
		return errors.New("Verify Toggl entry")
	}
	return archive(path, q, answer.ID, false)
}
func queue(dir string) []string {
	f, _ := filepath.Glob(filepath.Join(dir, "*.pending"))
	r, _ := filepath.Glob(filepath.Join(dir, "*.remove"))
	return append(f, r...)
}
func (a *API) sync(dir string, c Config, manual bool) string {
	files := queue(dir)
	if len(files) == 0 {
		if !manual {
			return "Up to date"
		}
		var me struct{ ID int64 }
		if _, err := a.request("GET", "/me", nil, &me); err != nil {
			return err.Error()
		}
		if me.ID != c.User {
			return "Check account"
		}
		return "Toggl connected"
	}
	var status string
	// Do not let ambiguous requests block delivery of other sessions.
	var review, normal []string
	for _, p := range files {
		var q Item
		if load(p, &q) == nil && q.Uncertain {
			review = append(review, p)
		} else {
			normal = append(normal, p)
		}
	}
	files = append(normal, review...)
	for i, p := range files {
		if i >= 6 && status != "" {
			return status
		}
		if i >= 6 {
			return "More queued"
		}
		err := a.upload(p, c)
		if err != nil {
			status = err.Error()
			if strings.Contains(status, "Check Toggl history") || strings.Contains(status, "HTTP 404") || strings.Contains(status, "HTTP 400") || status == "Check account" {
				continue
			}
			break
		}
	}
	if status != "" {
		return status
	}
	return "Synced"
}
