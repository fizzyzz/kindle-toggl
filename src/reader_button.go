package main

import (
	"os"
	"sync/atomic"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

var menuID atomic.Uint64

// A release is only valid for the menu and timer state shown on press.
type menuTap struct {
	started  time.Time
	id       uint64
	running  bool
	settings bool
}

func (m menuTap) valid(running bool) bool {
	return m.id == menuID.Load() && m.running == running
}

// Use the original X event times so a slow redraw cannot turn a hold into a tap.
func (m menuTap) released(ms uint32) (menuTap, bool) {
	switch {
	case ms < 650:
		return m, true
	case ms >= 950 && ms < 7000:
		m.settings = true
		return m, true
	default:
		return m, false
	}
}

func (m menuTap) present(clicks chan<- menuTap) {
	defer func() {
		if recover() != nil {
			diag("reader button error")
		}
	}()
	valid := func() bool { return menuID.Load() == m.id }
	time.Sleep(180 * time.Millisecond)
	if !valid() {
		return
	}
	display := os.Getenv("DISPLAY")
	if display == "" {
		display = ":0"
	}
	c, err := xgb.NewConnDisplay(display)
	if err != nil {
		return
	}
	defer c.Close()
	setup := x.Setup(c)
	screen := setup.DefaultScreen(c)
	if screen.WidthInPixels != 758 || screen.HeightInPixels != 1024 {
		return
	}
	bpp := 0
	for _, f := range setup.PixmapFormats {
		if f.Depth == screen.RootDepth {
			bpp = int(f.BitsPerPixel) / 8
		}
	}
	if bpp < 1 || bpp > 4 {
		return
	}
	strip := make([]byte, stripWidth*stripHeight)
	// After mapping, avoid our own pixels and only recheck the native icons.
	visible := func(mapped bool) bool {
		if !valid() {
			return false
		}
		left := 0
		if mapped {
			left = 256
		}
		width := stripWidth - left
		reply, e := x.GetImage(c, x.ImageFormatZPixmap, x.Drawable(screen.Root), int16(left), stripY, uint16(width), stripHeight, 0xffffffff).Reply()
		if e != nil || reply == nil || len(reply.Data) < width*stripHeight*bpp {
			return false
		}
		for j := 0; j < stripHeight; j++ {
			for i := 0; i < width; i++ {
				k := (j*width + i) * bpp
				gray := reply.Data[k]
				if bpp == 2 {
					gray = ((gray >> 5) | (reply.Data[k+1] << 3)) << 2
				}
				strip[j*stripWidth+left+i] = gray
			}
		}
		return footerVisible(strip) && valid()
	}
	// Keep a single connection for the active book. The daemon cancels it
	// on sleep, reader exit, settings, or a fresh menu event.
	var pixels []byte
	waitMenu(valid, func() bool { return visible(false) }, func() bool {
		if !reader() || !valid() {
			return false
		}
		if pixels == nil {
			pixels = make([]byte, buttonWidth*buttonHeight*bpp)
			for i, v := range footerImage(m.running).Pix {
				for k := 0; k < bpp; k++ {
					pixels[i*bpp+k] = v
				}
			}

		}
		return m.mapButton(c, screen, pixels, valid, visible, clicks)
	}, time.Sleep)
}

// Quick checks while the reader paints the toolbar, then a low-rate
// fallback for missed touch events. A transient redraw restarts detection.
func waitMenu(valid, detect, display func() bool, sleep func(time.Duration)) {
	misses := 0
	for valid() {
		if detect() && valid() {
			if display() {
				return
			}
			misses = 0
		}
		if !valid() {
			return
		}
		delay := 150 * time.Millisecond
		if misses >= 18 {
			delay = 1500 * time.Millisecond
		}
		sleep(delay)
		misses++
	}
}
func (m menuTap) mapButton(c *xgb.Conn, screen *x.ScreenInfo, pixels []byte, valid func() bool, visible func(bool) bool, clicks chan<- menuTap) bool {
	w, e := x.NewWindowId(c)
	if e != nil {
		return false
	}
	mask := uint32(x.EventMaskExposure | x.EventMaskButtonPress | x.EventMaskButtonRelease)
	if x.CreateWindowChecked(c, screen.RootDepth, w, screen.Root, buttonX, buttonY, buttonWidth, buttonHeight, 0, x.WindowClassInputOutput, screen.RootVisual, x.CwBackPixel|x.CwOverrideRedirect|x.CwEventMask, []uint32{screen.WhitePixel, 1, mask}).Check() != nil {
		return false
	}
	defer func() { x.DestroyWindow(c, w); c.Sync() }()
	gc, e := x.NewGcontextId(c)
	d := x.Drawable(w)
	if e != nil || x.CreateGCChecked(c, gc, d, 0, nil).Check() != nil {
		return false
	}
	defer x.FreeGC(c, gc)
	if !valid() || !visible(false) || x.MapWindowChecked(c, w).Check() != nil {
		return false
	}

	if m.running && !m.started.IsZero() {
		done := make(chan struct{})
		defer close(done)
		go showBadge(session{at: m.started}, done)
	}
	var down x.Timestamp
	pressed := false
	nextCheck := time.Now().Add(350 * time.Millisecond)
	dirty := true
	for valid() {
		if time.Now().After(nextCheck) {
			if !visible(true) {
				return false
			}
			nextCheck = time.Now().Add(350 * time.Millisecond)
		}
		for {
			ev, err := c.PollForEvent()
			if err != nil {
				return false
			}
			if ev == nil {
				break
			}
			switch v := ev.(type) {
			case x.ExposeEvent:
				dirty = true
			case x.ButtonPressEvent:
				if v.Event == w && v.Detail == 1 {
					down = v.Time
					pressed = true
				}
			case x.ButtonReleaseEvent:
				tap, ok := m.released(uint32(v.Time - down))
				if v.Event == w && v.Detail == 1 && pressed && ok && v.EventX >= 0 && v.EventY >= 0 && v.EventX < buttonWidth && v.EventY < buttonHeight && visible(true) {
					select {
					case clicks <- tap:
						return true
					default:
					}
					return false
				}
				pressed = false
			}
		}
		if dirty {
			x.PutImage(c, x.ImageFormatZPixmap, d, gc, buttonWidth, buttonHeight, 0, 0, 0, screen.RootDepth, pixels)
			c.Sync()
			dirty = false
		}
		time.Sleep(45 * time.Millisecond)
	}
	return true
}
