package main

import (
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shape"
	x "github.com/jezek/xgb/xproto"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"image"
	"image/draw"
	"os"
	"sync/atomic"
	"time"
)

var badgeID atomic.Uint32

func badgeImage(p *panel, elapsed int64) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, 196, 36))
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Src: image.White, Face: p.face(-23)}
	msg := "T   " + clock(elapsed)
	d.Dot = fixed.P((196-d.MeasureString(msg).Ceil())/2, 26)
	d.DrawString(msg)
	return img
}

// A short-lived, input-transparent X11 overlay; never intercept Kindle controls.
func showBadge(s session, id uint32) {
	defer func() {
		if recover() != nil {
			diag("timer display error")
		}
	}()
	time.Sleep(600 * time.Millisecond)
	valid := func() bool { return badgeID.Load() == id && reader() && badgeID.Load() == id }
	if !valid() {
		return
	}
	if !badgeWindow(s, valid, id) && valid() {
		show(clock(s.elapsed(time.Now())))
	}
}
func badgeWindow(s session, valid func() bool, id uint32) bool {
	display := os.Getenv("DISPLAY")
	if display == "" {
		display = ":0"
	}
	c, e := xgb.NewConnDisplay(display)
	if e != nil {
		return false
	}
	defer c.Close()
	setup := x.Setup(c)
	screen := setup.DefaultScreen(c)
	bpp := 0
	for _, f := range setup.PixmapFormats {
		if f.Depth == screen.RootDepth {
			bpp = int(f.BitsPerPixel) / 8
		}
	}
	if bpp < 1 || bpp > 4 || shape.Init(c) != nil {
		return false
	}
	w, e := x.NewWindowId(c)
	if e != nil {
		return false
	}
	if x.CreateWindowChecked(c, screen.RootDepth, w, screen.Root, int16(screen.WidthInPixels/2)-98, 0, 196, 36, 0, x.WindowClassInputOutput, screen.RootVisual, x.CwBackPixel|x.CwOverrideRedirect, []uint32{screen.BlackPixel, 1}).Check() != nil {
		return false
	}
	if shape.RectanglesChecked(c, shape.SoSet, shape.SkInput, 0, w, 0, 0, nil).Check() != nil {
		return false
	}
	gc, e := x.NewGcontextId(c)
	if e != nil {
		return false
	}
	d := x.Drawable(w)
	if x.CreateGCChecked(c, gc, d, 0, nil).Check() != nil {
		return false
	}
	p := &panel{}
	p.face(-23)
	if !valid() {
		return true
	}
	if x.MapWindowChecked(c, w).Check() != nil {
		return false
	}
	defer func() { x.DestroyWindow(c, w); c.Sync() }()
	data := make([]byte, 196*36*bpp)
	end := time.Now().Add(time.Duration(seconds[current().Display]) * time.Second)
	for n := 0; time.Now().Before(end); n++ {
		if n > 0 && !valid() {
			break
		}
		img := badgeImage(p, s.elapsed(time.Now()))
		for i, v := range img.Pix {
			j := i * bpp
			if bpp == 2 {
				g := uint16(v>>3)<<11 | uint16(v>>2)<<5 | uint16(v>>3)
				data[j] = byte(g)
				data[j+1] = byte(g >> 8)
			} else {
				for k := 0; k < bpp; k++ {
					data[j+k] = v
				}
			}
		}
		x.PutImage(c, x.ImageFormatZPixmap, d, gc, 196, 36, 0, 0, 0, screen.RootDepth, data)
		c.Sync()
		until := time.Now().Add(time.Second - time.Since(s.at)%time.Second)
		if end.Before(until) {
			until = end
		}
		for time.Now().Before(until) {
			if badgeID.Load() != id {
				return true
			}
			time.Sleep(70 * time.Millisecond)
		}
	}
	return true
}
