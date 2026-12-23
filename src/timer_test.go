package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func cfg() Config { return Config{"test-only", 25, 44, "Чтение", 8} }
func TestBook(t *testing.T) {
	data := make([]byte, 240)
	binary.BigEndian.PutUint32(data[78:], 90)
	binary.BigEndian.PutUint32(data[86:], 240)
	copy(data[106:], "MOBI")
	binary.BigEndian.PutUint32(data[174:], 110)
	binary.BigEndian.PutUint32(data[178:], 6)
	copy(data[200:], "Sample")
	if mobi(bytes.NewReader(data)) != "Sample" {
		t.Fatal("metadata")
	}
	if fileTitle("Sample_0123456789.azw3") != "Sample" {
		t.Fatal("fallback")
	}
}
func TestGestures(t *testing.T) {
	for _, protocol := range []string{"MT-A", "MT-B", "button"} {
		g := gesture{maxX: 757, maxY: 1023}
		var now time.Duration
		tap := func(x, y, ms int) string {
			now += 130 * time.Millisecond
			if protocol == "MT-B" {
				g.feed(3, 57, 15, now)
			}
			if protocol == "button" {
				g.feed(1, 330, 1, now)
				g.feed(3, 0, x, now)
				g.feed(3, 1, y, now)
			} else {
				g.feed(3, 53, x, now)
				g.feed(3, 54, y, now)
			}
			g.feed(0, 0, 0, now)
			now += time.Duration(ms) * time.Millisecond
			if protocol == "MT-B" {
				g.feed(3, 57, -1, now)
			}
			if protocol == "button" {
				g.feed(1, 330, 0, now)
			}
			return g.feed(0, 0, 0, now)
		}
		for i := 0; i < 5; i++ {
			if tap(377, 900, 80) != "" {
				t.Fatal("outside")
			}
		}
		if tap(103, 45, 90) != "menu" {
			t.Fatal("top tap")
		}
		if tap(366, 50, 80) != "menu" || tap(366, 50, 80) != "menu" || tap(366, 50, 80) != "toggle" || tap(360, 22, 951) != "status" {
			t.Fatal(protocol)
		}
	}
}
func TestPairAndTitle(t *testing.T) {
	d := t.TempDir()
	p := d + "/pair.json"
	c := cfg()
	if save(p, c) != nil {
		t.Fatal("write")
	}
	got, e := config(d, p)
	if e != nil || got != c || exists(p) {
		t.Fatal(e)
	}
	s := session{time.Now(), bookTitle(c.Description)}
	if s.name != c.Description {
		t.Fatal(s.name)
	}
	rec := s.item(s.at.Add(5*time.Minute+987*time.Millisecond), c).Record
	if rec.Project != 44 || rec.Duration != 300 || rec.Description != s.name {
		t.Fatal(rec)
	}
}
func TestToggl(t *testing.T) {
	for _, mode := range []string{"ok", "offline", "unauthorized", "lost", "uncertain"} {
		t.Run(mode, func(t *testing.T) {
			d := t.TempDir()
			p := d + "/test.pending"
			c := cfg()
			start := time.Now()
			q := session{start, "Северный ветер"}.item(start.Add(65*time.Second), c)
			save(p, q)
			posts := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				u, p, ok := r.BasicAuth()
				if !ok || u != c.Token || p != "api_token" {
					t.Error("bad auth")
				}
				if r.Method == "POST" {
					posts++
					if r.URL.Path != "/workspaces/25/time_entries" {
						t.Error("path")
					}
					var entry Entry
					json.NewDecoder(r.Body).Decode(&entry)
					if entry != q.Record || entry.Project != 44 || entry.Duration != 65 {
						t.Error("entry")
					}
					if mode == "unauthorized" {
						w.WriteHeader(401)
						return
					}
					if mode == "lost" || mode == "uncertain" {
						fmt.Fprint(w, "{")
						return
					}
					entry.ID = 70
					json.NewEncoder(w).Encode(entry)
				} else {
					if r.URL.Path != "/me/time_entries" || r.URL.Query().Get("start_date") == "" {
						t.Error("reconcile")
					}
					entry := q.Record
					entry.ID = 70
					if mode == "uncertain" {
						entry.Project++
					}
					json.NewEncoder(w).Encode([]Entry{entry})
				}
			}))
			defer server.Close()
			a := &API{server.Client(), server.URL, c.Token}
			if mode == "offline" {
				server.Close()
			}
			msg := a.sync(d, c, false)
			if mode == "lost" || mode == "uncertain" {
				msg = a.sync(d, c, false)
				if posts != 1 {
					t.Error("duplicate")
				}
			}
			if mode == "ok" || mode == "lost" {
				if exists(p) || msg != "Synced" {
					t.Fatal(msg)
				}
			} else {
				var got Item
				if load(p, &got) != nil || got.Uncertain != (mode == "uncertain") {
					t.Fatal("queue", msg)
				}
			}
		})
	}
}
