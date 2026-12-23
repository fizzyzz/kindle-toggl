package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func status(msg string) {
	save(private+"/status", msg)
	if exists(usb + "/version") {
		save(usb+"/status.txt", msg)
	}
}

var readerSettings atomic.Bool

func show(msg string) {
	go func() {
		time.Sleep(360 * time.Millisecond)
		if !readerSettings.Load() && reader() {
			command("/usr/sbin/eips", "0", "0", fmt.Sprintf("%-28s", "Toggl "+msg))
		}
	}()
}
func notice(msg string) { os.WriteFile(run+"/ready", []byte(msg+"\n"), 0600) }
func sleepEvents(events chan<- time.Time) {
	for {
		out, err := exec.Command("lipc-wait-event", "-s", "1800", "com.lab126.powerd", "goingToScreenSaver").Output()
		if err == nil && strings.TrimSpace(string(out)) != "" {
			select {
			case events <- time.Now():
			default:
			}
		} else {
			time.Sleep(3 * time.Second)
		}
	}
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "check" {
		fmt.Print("OK")
		return
	}
	debug.SetMemoryLimit(24 << 20)
	lock, err := os.OpenFile(run+"/daemon.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return
	}
	defer lock.Close()
	if os.MkdirAll(private, 0700) != nil {
		notice("Settings storage error")
		return
	}
	c, err := config(private, usb+"/pair.json")
	if err != nil {
		notice(err.Error())
		status(err.Error())
		return
	}
	os.WriteFile(run+"/worker-v043", []byte("0.4.3"), 0600)
	loadControls(private)
	a := api(c.Token)
	wake := make(chan bool, 2)
	sleep := make(chan time.Time, 1)
	var busy atomic.Bool
	var retry retryState
	completed := make(chan string, 1)
	var followUp, full bool
	var lastPull time.Time
	var previousRoute string
	go sleepEvents(sleep)
	syncNow := func(manual bool) {
		if busy.CompareAndSwap(false, true) {
			if manual {
				lastPull = time.Now()
			}
			go func() {
				result := a.exchange(private, c, manual)
				status(result)
				syncRevision.Add(1)
				completed <- result
				if result == "Synced" {
					show(result)
				}
			}()
		} else if manual {
			followUp, full = true, true
		}
	}
	var s *session
	clicks := make(chan menuTap, 1)
	presentMenu := func(withTime bool) {
		m := menuTap{id: menuID.Add(1), running: s != nil}
		go m.present(clicks)
		if withTime && s != nil {
			go showBadge(*s, badgeID.Add(1))
		}
	}
	var pending *Item
	var pendingPath string
	persist := func() bool {
		if pending == nil {
			return true
		}
		if save(pendingPath, pending) != nil {
			status("Storage error")
			return false
		}
		changes.Add(1)
		pending = nil
		select {
		case wake <- false:
		default:
		}
		return true
	}
	finish := func(end time.Time, visible bool) {
		if s == nil {
			return
		}
		badgeID.Add(1)
		q := s.item(end, c)
		pending = &q
		pendingPath = fmt.Sprintf("%s/%d.pending", private, s.at.UnixNano())
		s = nil
		if persist() {
			if visible {
				show("Saved " + clock(q.Record.Duration))
			}
		} else if visible {
			show("Storage error")
		}
	}
	fd := -1
	var g gesture
	closeTouch := func() {
		menuID.Add(1)
		badgeID.Add(1)
		if fd >= 0 {
			syscall.Close(fd)
			fd = -1
		}
	}
	defer closeTouch()
	var nextCheck, blocked, armedUntil time.Time
	var lastSync time.Time
	started := time.Now()

	closedPanel := make(chan uint32, 1)
	launchPanel := func(inBook bool) {
		id := previewID.Add(1)
		scope := Config{Project: c.Project, Workspace: c.Workspace, User: c.User}
		if inBook {
			closeTouch()
			readerSettings.Store(true)
		}
		go func() {
			openPanel(private, wake, id, scope, inBook)
			if inBook {
				closedPanel <- id
			}
		}()
		if time.Since(lastPull) > 2*time.Second {
			syncNow(true)
			lastSync = time.Now()
		}
	}
	first := true
	for {
		now := time.Now()
		if exists(run + "/stop") {
			finish(now, false)
			if persist() {
				os.Remove(run + "/stop")
				return
			}
		}

		if exists(run + "/settings") {
			os.Remove(run + "/settings")
			launchPanel(false)
		}
		if exists(run + "/arm") {
			os.Remove(run + "/arm")
			armedUntil = now.Add(2 * time.Minute)
		}
		if first {
			notice("Toggl ON")
			first = false
			if len(queue(private)) > 0 && !busy.Load() {
				syncNow(false)
				lastSync = now
			}
		}
		select {
		case id := <-closedPanel:
			readerSettings.Store(false)
			nextCheck = time.Time{}
			if id == previewID.Load() && exists(usb+"/version") && reader() {
				presentMenu(true)
			}
		case outcome := <-completed:
			busy.Store(false)
			retry.result(outcome, now)
			if followUp {
				followUp = false
				lastSync = now
				syncNow(full)
				full = false
			}
		case end := <-sleep:
			previewID.Add(1)
			if s != nil && !end.Before(s.at) {
				finish(end, false)
			}
			closeTouch()
			armedUntil = time.Time{}
			blocked = now.Add(3 * time.Second)
		case manual := <-wake:
			if !busy.Load() {
				syncNow(manual)
				lastSync = now
			} else {
				followUp = true
				full = full || manual
			}
		default:
		}
		if now.After(nextCheck) {
			persist()
			waiting := len(queue(private)) > 0
			route := networkRoute()
			if route == "" {
				previousRoute = ""
			}
			pull := route != "" && (route != previousRoute || now.Sub(lastPull) >= 10*time.Minute)
			upload := retry.ready(now, route, lastSync, busy.Load(), waiting)
			if !busy.Load() && (pull || upload) && now.After(blocked) && exists(usb+"/version") && command("lipc-get-prop", "com.lab126.powerd", "state") == "active" {
				if pull {
					previousRoute = route
					pull = now.Sub(lastPull) > 5*time.Second && hasArchive(private)
					lastPull = now
				}
				if pull || upload {
					lastSync = now
					syncNow(pull)
				}
			}
			active := now.After(blocked) && exists(usb+"/version") && reader()
			if active && !readerSettings.Load() {
				if fd < 0 {
					fd, g = openTouch()
					if fd >= 0 {
						presentMenu(false)
					}
					if fd < 0 {
						status("No touch. Use Toggl Start")
					}
				}
				if s == nil && now.Before(armedUntil) && pending == nil {
					armedUntil = time.Time{}
					s = &session{now, bookTitle(c.Description)}
					if fd >= 0 {
						presentMenu(false)
					}
					show("Start 00:00:00")
				}

			} else if !active {
				closeTouch()
				finish(now, false)
			}
			nextCheck = time.Now().Add(2 * time.Second)
		}
		if fd >= 0 {
			action := readTouch(fd, &g)
			fromButton := false
			select {
			case tap := <-clicks:
				if action == "" && tap.valid(s != nil) {
					if tap.settings {
						action = "settings"
					} else {
						action = "toggle"
					}
					fromButton = true
					g.n = 0
				}
			default:
			}
			if action != "" && reader() {
				now = time.Now()
				if action == "settings" {
					launchPanel(true)
				} else if action == "menu" {
					presentMenu(true)
				} else if action == "toggle" {
					armedUntil = time.Time{}
					if s != nil {
						finish(now, true)
					} else if persist() {
						s = &session{now, bookTitle(c.Description)}
						if !fromButton {
							show("Start 00:00:00")
						}
					} else {
						show("Storage error")
					}
					presentMenu(fromButton)
				} else if s != nil {
					show(clock(s.elapsed(now)))
				} else {
					show(fmt.Sprintf("Idle | Queue %d", len(queue(private))))
				}
			}
			time.Sleep(60 * time.Millisecond)
		} else if time.Since(started) < 5*time.Second {
			time.Sleep(200 * time.Millisecond)
		} else {
			time.Sleep(600 * time.Millisecond)
		}
	}
}
