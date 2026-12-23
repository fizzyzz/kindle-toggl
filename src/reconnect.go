package main

import (
	"os"
	"strings"
	"time"
)

// Read kernel routing state without waking Wi-Fi or querying Toggl.
func networkRoute() string {
	data, _ := os.ReadFile("/proc/net/route")
	return defaultRoute(string(data))
}
func defaultRoute(data string) string {
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) >= 8 && f[0] != "lo" && f[1] == "00000000" && f[7] == "00000000" {
			return f[0] + "/" + f[2]
		}
	}
	return ""
}

type retryState struct {
	route   string
	due     time.Time
	backoff time.Duration
}

func (r *retryState) ready(now time.Time, route string, last time.Time, busy, waiting bool) bool {
	if !waiting {
		*r = retryState{}
		return false
	}
	if route != r.route {
		r.route = route
		r.due = time.Time{}
		r.backoff = 0
		if route != "" {
			r.due = now.Add(2 * time.Second)
		}
	}
	if busy {
		return false
	}
	if !r.due.IsZero() {
		return !now.Before(r.due)
	}
	return now.Sub(last) >= 5*time.Minute
}
func (r *retryState) result(msg string, now time.Time) {
	r.due = time.Time{}
	switch msg {
	case "More queued":
		r.due = now.Add(12 * time.Second)
	case "Check Wi-Fi / clock":
		if r.route != "" {
			if r.backoff == 0 {
				r.backoff = 15 * time.Second
			} else {
				r.backoff *= 2
			}
			if r.backoff > 5*time.Minute {
				r.backoff = 5 * time.Minute
			}
			r.due = now.Add(r.backoff)
		}
	default:
		r.backoff = 0
	}
}
