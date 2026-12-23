package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type remoteChange struct {
	ID        int64
	Workspace int64 `json:"workspace_id"`
	User      int64 `json:"user_id"`
	WID       int64
	UID       int64
	Removed   string `json:"server_deleted_at"`
	DeletedAt string `json:"deleted_at"`
	Deleted   bool
}
type changeList []remoteChange

func (l *changeList) UnmarshalJSON(b []byte) error {
	var envelope struct{ Items []remoteChange }
	var err error
	if len(b) > 0 && b[0] == '[' {
		err = json.Unmarshal(b, &envelope.Items)
	} else {
		err = json.Unmarshal(b, &envelope)
	}
	if err != nil || envelope.Items == nil {
		return errors.New("Bad reply")
	}
	*l = envelope.Items
	return nil
}
func (r remoteChange) removedFor(c Config) bool {
	if r.ID <= 0 || (r.Workspace != 0 && r.Workspace != c.Workspace) || (r.WID != 0 && r.WID != c.Workspace) || (r.User != 0 && r.User != c.User) || (r.UID != 0 && r.UID != c.User) {
		return false
	}
	_, a := time.Parse(time.RFC3339, r.Removed)
	_, b := time.Parse(time.RFC3339, r.DeletedAt)
	return r.Deleted || a == nil || b == nil
}
func hasArchive(dir string) bool {
	for _, ext := range []string{"done", "remove"} {
		files, _ := filepath.Glob(dir + "/*." + ext)
		if len(files) > 0 {
			return true
		}
	}
	return false
}
func (a *API) pullDeleted(dir string, c Config) error {
	now := time.Now().Unix()
	cursor := fmt.Sprintf("%s/pull-%d-%d-%d", dir, c.User, c.Workspace, c.Project)
	var since int64
	if load(cursor, &since) != nil || since <= 0 || since > now {
		since = now - 7*86400
	}
	var updates changeList
	if _, err := a.request("GET", fmt.Sprintf("/me/time_entries?since=%d", since-3600), nil, &updates); err != nil {
		return err
	}
	deleted := map[int64]bool{}
	for _, r := range updates {
		if r.removedFor(c) {
			deleted[r.ID] = true
		}
	}
	if len(deleted) > 0 {
		entriesMu.Lock()
		defer entriesMu.Unlock()
		for _, r := range history(dir, c) {
			if !deleted[r.q.Record.ID] {
				continue
			}
			for _, suffix := range []string{".done", ".remove"} {
				path := r.key + suffix
				if !exists(path) {
					continue
				}
				var q Item
				if load(path, &q) != nil || !owner(q, c) || q.Record.ID != r.q.Record.ID {
					continue
				}
				if err := os.Remove(path); err != nil {
					return errors.New("Check storage")
				}
				changes.Add(1)
			}
		}
	}
	if now-since > 1800 {
		return save(cursor, now)
	}
	return nil
}
func (a *API) exchange(dir string, c Config, pull bool) string {
	if !pull || !hasArchive(dir) {
		return a.sync(dir, c, pull)
	}
	err := a.pullDeleted(dir, c)
	result := a.sync(dir, c, false)
	if err != nil && (result == "Up to date" || result == "Synced") {
		return err.Error()
	}
	return result
}
