package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPull(t *testing.T) {
	c := Config{Workspace: 2, Project: 3, User: 4}
	dir := t.TempDir()
	for i, ext := range []string{"done", "done", "remove", "pending", "done"} {
		q := Item{Record: Entry{ID: int64(i + 1), Created: "Kindle Toggl", Workspace: 2, Project: 3, Duration: 60, Start: time.Now()}, User: 4}
		if i == 4 {
			q.User = 5
		}
		if err := save(fmt.Sprintf("%s/%d.%s", dir, i+1, ext), q); err != nil {
			t.Fatal(err)
		}
	}
	p := panel{dir: dir, journal: journal{scope: c}}
	p.tap("history")
	p.selected[dir+"/1"] = true
	for _, body := range []string{"failure", "[]", `[{"id":1,"workspace_id":7,"deleted":true}]`, `{"items":[{"id":1,"server_deleted_at":"2026-01-01T10:01:00Z"},{"id":3,"deleted":true},{"id":4,"deleted":true},{"id":5,"deleted":true}]}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Query().Get("since") == "" {
				t.Error(r.Method, r.URL)
			}
			if body == "failure" {
				w.WriteHeader(503)
				return
			}
			fmt.Fprint(w, body)
		}))
		a := API{client: srv.Client(), base: srv.URL}
		err := a.pullDeleted(dir, c)
		srv.Close()
		if (err != nil) != (body == "failure") {
			t.Fatal(err)
		}
		if body[0] != '{' && len(history(dir, c)) != 4 {
			t.Fatal("lost sessions")
		}
	}
	p.refresh()
	if len(p.records) != 2 || len(p.selected) != 0 || !exists(dir+"/2.done") || !exists(dir+"/4.pending") || !exists(dir+"/5.done") {
		t.Fatal("incorrect purge")
	}
}
func TestControls(t *testing.T) {
	defer preferences.Store(nil)
	p := panel{dir: t.TempDir()}
	if err := save(p.dir+"/controls", controls{Gesture: 1}); err != nil {
		t.Fatal(err)
	}
	loadControls(p.dir)
	p.tap("60")
	preferences.Store(nil)
	loadControls(p.dir)
	if seconds[current().Display] != 60 {
		t.Fatal(current())
	}
	g := gesture{maxX: 100, maxY: 100}
	tap := func(ms, d int) string {
		at := time.Duration(ms) * time.Millisecond
		g.feed(3, 53, 50, at)
		g.feed(3, 54, 5, at)
		g.feed(0, 0, 0, at)
		return g.feed(0, 0, 0, at+time.Duration(d)*time.Millisecond)
	}
	if tap(100, 50) != "menu" || tap(300, 50) != "toggle" {
		t.Fatal("double")
	}
	preferences.Store(&controls{Gesture: 2})
	if tap(600, 1500) != "toggle" || tap(2500, 100) != "menu" {
		t.Fatal("hold")
	}
}
