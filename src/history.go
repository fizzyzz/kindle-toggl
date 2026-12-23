package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A successful POST is the authority for remote deletion. A possible match
// from a reconciliation GET alone must never authorize deletion.
var changes atomic.Uint64
var entriesMu sync.Mutex
var errReview = errors.New("Check Toggl history")

func owner(q Item, c Config) bool {
	return c.User > 0 && c.Workspace > 0 && q.User == c.User && q.Record.Workspace == c.Workspace && q.Record.Project == c.Project && q.Record.Created == "Kindle Toggl"
}
func recordPath(path string) string { return strings.TrimSuffix(path, filepath.Ext(path)) }
func archive(path string, q Item, id int64, recovered bool) error {
	q.Uncertain = false
	q.Record.ID = id
	q.Recovered = recovered
	if err := save(path, q); err != nil {
		return err
	}
	defer changes.Add(1)
	return os.Rename(path, recordPath(path)+".done")
}

type row struct {
	key   string
	q     Item
	state string
}

func history(dir string, c Config) []row {
	var list []row
	paths, _ := filepath.Glob(dir + "/*.done")
	paths = append(paths, queue(dir)...)
	seen := map[string]bool{}
	for _, path := range paths {
		var q Item
		k := recordPath(path)
		if seen[k] || load(path, &q) != nil || !owner(q, c) {
			continue
		}
		seen[k] = true
		state := "В очереди"
		switch {
		case strings.HasSuffix(path, ".remove"):
			state = "К удалению"
		case q.Uncertain || q.Recovered:
			state = "Проверка"
		case q.Record.ID > 0:
			state = "В Toggl"
		}
		list = append(list, row{k, q, state})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].q.Record.Start.After(list[j].q.Record.Start) })
	return list
}
func deletable(r row) bool {
	return !r.q.Uncertain && !r.q.Recovered && r.state != "К удалению"
}
func markRemoval(list []row, c Config) (int, error) {
	if !entriesMu.TryLock() {
		return 0, errors.New("Идёт обмен с Toggl. Повтори позже.")
	}
	defer entriesMu.Unlock()
	defer changes.Add(1)
	n := 0
	for _, r := range list {
		if !deletable(r) {
			continue
		}
		path := r.key + ".done"
		if !exists(path) {
			path = r.key + ".pending"
		}
		var q Item
		if load(path, &q) != nil || !owner(q, c) || q.Uncertain || q.Recovered || !q.Record.Start.Equal(r.q.Record.Start) || q.Record.Description != r.q.Record.Description || q.Record.Duration != r.q.Record.Duration {
			continue
		}
		var err error
		if q.Record.ID > 0 {
			err = os.Rename(path, r.key+".remove")
		} else if strings.HasSuffix(path, ".pending") {
			err = os.Remove(path)
		} else {
			continue
		}
		if err != nil {
			return n, errors.New("Не удалось обновить историю")
		}
		n++
	}
	return n, nil
}
func (a *API) removeRemote(path string, c Config) error {
	var q Item
	if load(path, &q) != nil || !owner(q, c) || q.Uncertain || q.Recovered || q.Record.ID <= 0 {
		return errReview
	}
	_, err := a.request("DELETE", fmt.Sprintf("/workspaces/%d/time_entries/%d", c.Workspace, q.Record.ID), nil, nil)
	if err != nil {
		return err
	}
	defer changes.Add(1)
	return os.Remove(path)
}

type totals struct {
	today, week, total int64
	count              int
	titles             []string
	times              map[string]int64
}

func stats(rows []row, now time.Time) totals {
	t := totals{times: map[string]int64{}}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	week := day.AddDate(0, 0, -6)
	for _, r := range rows {
		if r.state == "К удалению" {
			continue
		}
		e := r.q.Record
		t.count++
		t.total += e.Duration
		if !e.Start.Before(week) {
			t.week += e.Duration
		}
		if !e.Start.Before(day) {
			t.today += e.Duration
		}
		if _, ok := t.times[e.Description]; !ok {
			t.titles = append(t.titles, e.Description)
		}
		t.times[e.Description] += e.Duration
	}
	sort.Slice(t.titles, func(i, j int) bool {
		a, b := t.titles[i], t.titles[j]
		if t.times[a] == t.times[b] {
			return a < b
		}
		return t.times[a] > t.times[b]
	})
	return t
}
