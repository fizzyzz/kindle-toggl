package main

import (
	"fmt"
	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	"image"
	"os"
	"time"
)

func onLibrary() bool {
	if command("lipc-get-prop", "com.lab126.powerd", "state") != "active" {
		return false
	}
	switch command("lipc-get-prop", "com.lab126.appmgrd", "activeApp") {
	case "com.lab126.booklet.home", "tech.hackerdude.shell_integration.launcher":
		return true
	}
	return false
}
func diag(code string) {
	if exists(usb + "/version") {
		save(usb+"/panel-status.txt", code)
	}
}
func openPanel(dir string, wake chan<- bool, id uint32, scope Config, fromReader bool) {
	defer func() {
		if recover() != nil {
			diag("panel error")
		}
	}()
	foreground := onLibrary
	if fromReader {
		foreground = reader
	} else {
		time.Sleep(2800 * time.Millisecond)
	}
	valid := func() bool { return id == previewID.Load() && exists(usb+"/version") && foreground() }
	if !valid() {
		return
	}
	p := &panel{dir: dir, wake: wake, journal: journal{scope: scope}}
	p.refresh()
	result := window(p, valid)
	diag(result)
	if !fromReader && result != "closed" && valid() {
		command("/mnt/us/libkh/bin/fbink", "-q", "-pmM", "-S", "2", "-y", "-2", fmt.Sprintf("Toggl Settings  /  Reading\nQueue %d    |    %s\nSettings unavailable: %s", p.count, p.status, result))
		time.Sleep(10 * time.Second) // Only the noninteractive error notice expires.
		if valid() {
			command("lipc-set-prop", "com.lab126.appmgrd", "start", "app://com.lab126.booklet.home")
		}
	}
}
func window(p *panel, valid func() bool) string {
	display := os.Getenv("DISPLAY")
	if display == "" {
		display = ":0"
	}
	c, e := xgb.NewConnDisplay(display)
	if e != nil {
		return "display"
	}
	defer c.Close()
	setup := x.Setup(c)
	s := setup.DefaultScreen(c)
	if s.WidthInPixels != 758 || s.HeightInPixels != 1024 {
		return "portrait"
	}
	bpp := 0
	for _, f := range setup.PixmapFormats {
		if f.Depth == s.RootDepth {
			bpp = int(f.BitsPerPixel) / 8
		}
	}
	if bpp < 1 || bpp > 4 {
		return "depth"
	}
	w, e := x.NewWindowId(c)
	if e != nil {
		return "window"
	}
	mask := uint32(x.EventMaskExposure | x.EventMaskButtonRelease | x.EventMaskButtonPress)
	if x.CreateWindowChecked(c, s.RootDepth, w, s.Root, 0, 0, 758, 1024, 0, x.WindowClassInputOutput, s.RootVisual, x.CwBackPixel|x.CwOverrideRedirect|x.CwEventMask, []uint32{s.WhitePixel, 1, mask}).Check() != nil {
		return "create"
	}
	gc, e := x.NewGcontextId(c)
	if e != nil {
		return "graphics"
	}
	d := x.Drawable(w)
	if x.CreateGCChecked(c, gc, d, 0, nil).Check() != nil {
		return "gc"
	}
	if !valid() {
		return "closed"
	}
	if x.MapWindowChecked(c, w).Check() != nil {
		return "map"
	}
	defer func() { x.DestroyWindow(c, w); c.Sync() }()
	diag("mapped")
	dirty := true
	var check, confirmAfter time.Time
	var prev *image.Gray
	for {
		if time.Now().After(check) {
			if !valid() {
				return "closed"
			}
			check = time.Now().Add(time.Second)
			if p.refresh() {
				dirty = true
				if p.msg == "Проверяю связь…" {
					p.msg = ""
				}
			}
		}
		for {
			ev, err := c.PollForEvent()
			if err != nil {
				return "X event"
			}
			if ev == nil {
				break
			}
			switch v := ev.(type) {
			case x.ExposeEvent:
				dirty = true
				prev = nil
			case x.ButtonReleaseEvent:
				pt := image.Pt(int(v.EventX), int(v.EventY))
				for _, k := range p.keys {
					if pt.In(k.box) {
						if k.value == "yes" && time.Now().Before(confirmAfter) {
							break
						}
						if k.value == "erase" {
							confirmAfter = time.Now().Add(650 * time.Millisecond)
						}
						if p.tap(k.value) {
							return "closed"
						}
						dirty = true
						break
					}
				}
			}
		}
		if dirty {
			img := p.render()
			if !valid() {
				return "closed"
			}
			stride := (758*bpp + 3) &^ 3
			data := make([]byte, 16*stride)
			for y := 0; y < 1024; y += 16 {
				block := img.Pix[y*758 : (y+16)*758]
				if prev != nil && sameBytes(block, prev.Pix[y*758:(y+16)*758]) {
					continue
				}
				for i, gray := range block {
					start := i/758*stride + i%758*bpp
					if bpp == 2 {
						v := uint16(gray>>3)<<11 | uint16(gray>>2)<<5 | uint16(gray>>3)
						data[start] = byte(v)
						data[start+1] = byte(v >> 8)
					} else {
						for j := 0; j < bpp; j++ {
							data[start+j] = gray
						}
					}
				}
				x.PutImage(c, x.ImageFormatZPixmap, d, gc, 758, 16, 0, int16(y), 0, s.RootDepth, data)
			}
			c.Sync()
			prev = img
			dirty = false
		}
		time.Sleep(45 * time.Millisecond)
	}
}
func sameBytes(a, b []byte) bool {
	for i, v := range a {
		if v != b[i] {
			return false
		}
	}
	return true
}
