package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const private = "/var/local/kindle-toggl"
const usb = "/mnt/us/toggl-timer"
const run = "/tmp/kindle-toggl"

func command(cmd string, args ...string) string {
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	b, err := exec.CommandContext(ctx, cmd, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func exists(path string) bool { _, e := os.Stat(path); return e == nil }
func config(dir, pair string) (Config, error) {
	var c Config
	dest := filepath.Join(dir, "account")
	src := dest
	if exists(pair) {
		src = pair
	}
	if load(src, &c) != nil || c.Token == "" || c.Workspace <= 0 || c.User <= 0 || c.Project <= 0 {
		return Config{}, errors.New("Pair on Mac first")
	}
	if src == pair {
		if save(dest, c) != nil {
			return Config{}, errors.New("Cannot save account")
		}
		if os.Remove(pair) != nil {
			return Config{}, errors.New("Remove pair.json")
		}
	}
	return c, nil
}

type session struct {
	at   time.Time
	name string
}

func (s session) elapsed(now time.Time) int64 { return int64(now.Sub(s.at) / time.Second) }
func (s session) item(now time.Time, c Config) Item {
	d := s.elapsed(now)
	if d < 1 {
		d = 1
	}
	return Item{Record: Entry{Start: s.at.UTC().Truncate(time.Second), Duration: d, Description: s.name, Workspace: c.Workspace, Project: c.Project, Created: "Kindle Toggl"}, User: c.User}
}
func clock(n int64) string { return fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60) }
func reader() bool {
	return command("lipc-get-prop", "com.lab126.powerd", "state") == "active" && command("lipc-get-prop", "com.lab126.appmgrd", "activeApp") == "com.lab126.booklet.reader"
}
