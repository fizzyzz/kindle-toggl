package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReconnect(t *testing.T) {
	r := retryState{}
	now := time.Now()
	last := now
	on := defaultRoute("Iface Destination Gateway Flags RefCnt Use Metric Mask\nwlan0 00000000 0101A8C0 0003 0 0 0 00000000")
	if on == "" || defaultRoute("wlan0 0001A8C0 00000000 0001 0 0 0 00FFFFFF") != "" {
		t.Fatal("route")
	}
	if r.ready(now, "", last, false, true) || r.ready(now.Add(5*time.Second), on, last, false, true) {
		t.Fatal("debounce")
	}
	if !r.ready(now.Add(8*time.Second), on, last, false, true) {
		t.Fatal("missed reconnect")
	}
	r.result("Check Wi-Fi / clock", now)
	if r.ready(now.Add(13*time.Second), on, last, false, true) || !r.ready(now.Add(16*time.Second), on, last, false, true) {
		t.Fatal("backoff")
	}
	if r.ready(now.Add(time.Hour), on, last, false, false) {
		t.Fatal("empty")
	}
	if !r.ready(now.Add(6*time.Minute), "", last, false, true) {
		t.Fatal("fallback")
	}
}
func picture(t *testing.T, p *panel, name string) {
	t.Helper()
	img := p.render()
	for i, k := range p.keys {
		if !k.box.In(img.Bounds()) {
			t.Fatal(k)
		}
		for _, l := range p.keys[:i] {
			if k.box.Overlaps(l.box) {
				t.Fatal(k, l)
			}
		}
	}
	if os.Getenv("PREVIEW") == "yes" {
		f, e := os.Create("../docs/" + name + ".png")
		if e != nil {
			t.Fatal(e)
		}
		png.Encode(f, img)
		f.Close()
	}
}
func TestJournal(t *testing.T) {
	d, c := t.TempDir(), cfg()
	now := time.Now().Truncate(24 * time.Hour).Add(15 * time.Hour)
	p := panel{dir: d, journal: journal{scope: c}, wake: make(chan bool, 1)}
	for i := 0; i < 8; i++ {
		at := now.AddDate(0, 0, -i)
		q := session{at, []string{"Северный ветер", "Город у моря", "История маяка"}[i%3]}.item(at.Add(1234*time.Second), c)
		path := fmt.Sprintf("%s/%d.pending", d, i)
		if i == 1 {
			save(path, q)
		} else {
			archive(path, q, int64(i+1), false)
		}
	}
	p.tap("history")
	if len(p.records) != 8 {
		t.Fatal("count")
	}
	p.tap("row-0")
	p.tap("row-1")
	picture(t, &p, "history")
	p.tap("next")
	p.tap("row-6")
	p.tap("prev")
	p.tap("erase")
	picture(t, &p, "confirm")
	if len(p.confirm) != 3 {
		t.Fatal("selection")
	}
	p.tap("no")
	if len(history(d, c)) != 8 || len(queue(d)) != 1 {
		t.Fatal("cancel")
	}
	p.tap("stats")
	picture(t, &p, "statistics")
	total := stats(p.records, now)
	if total.today != 1234 || total.week != 7*1234 || total.total != 8*1234 {
		t.Fatal(total)
	}
	p.tap("history")
	p.tap("erase")
	if len(p.confirm) != 0 || p.view != "history" {
		t.Fatal("empty selection")
	}
	p.tap("row-0")
	p.tap("erase")
	if len(p.confirm) != 1 {
		t.Fatal("selection")
	}
	p.tap("yes")
	if len(queue(d)) != 2 || stats(history(d, c), now).total != 7*1234 {
		t.Fatal("other rows changed")
	}
}
func TestCloudDelete(t *testing.T) {
	d, c := t.TempDir(), cfg()
	var attempt atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var e Entry
			json.NewDecoder(r.Body).Decode(&e)
			e.ID = 321
			json.NewEncoder(w).Encode(e)
			return
		}
		if r.Method != "DELETE" || r.URL.Path != "/workspaces/25/time_entries/321" {
			t.Error("wrong target", r.URL.Path)
		}
		if attempt.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	a := &API{server.Client(), server.URL, c.Token}
	now := time.Now()
	q := session{now, "Сеанс"}.item(now.Add(time.Minute), c)
	save(d+"/123.pending", q)
	if a.sync(d, c, false) != "Synced" {
		t.Fatal("post")
	}
	list := history(d, c)
	if len(list) != 1 || list[0].q.Record.ID != 321 {
		t.Fatal(list)
	}
	if n, e := markRemoval(list, c); n != 1 || e != nil {
		t.Fatal("mark")
	}
	if !strings.Contains(a.sync(d, c, false), "503") || len(queue(d)) != 1 {
		t.Fatal("lost removal")
	}
	if a.sync(d, c, false) != "Synced" || len(history(d, c)) != 0 || attempt.Load() != 2 {
		t.Fatal("retry")
	}
	archive(d+"/123.pending", q, 321, true)
	if n, _ := markRemoval(history(d, c), c); n != 0 {
		t.Fatal("recovered entry")
	}
	c.User++
	if len(history(d, c)) != 0 || attempt.Load() != 2 {
		t.Fatal("scope")
	}
}
