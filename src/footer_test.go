package main

import (
	"bytes"
	"image/png"
	"os"
	"testing"
	"time"
)

func TestReaderMenu(t *testing.T) {
	strip := bytes.Repeat([]byte{255}, stripHeight*stripWidth)
	if footerVisible(strip) || footerVisible(nil) {
		t.Fatal("empty page")
	}
	paint := func(x, y, w, h int) {
		for j := 0; j < h; j++ {
			clear(strip[(y+j)*stripWidth+x : (y+j)*stripWidth+x+w])
		}
	}
	paint(282, 31, 98, 2)
	paint(282, 69, 98, 2)
	paint(282, 31, 2, 40)
	paint(378, 31, 2, 40)
	if footerVisible(strip) {
		t.Fatal("empty rectangle")
	}
	paint(319, 41, 3, 20)
	paint(324, 41, 13, 20)
	paint(339, 41, 3, 20)
	if !footerVisible(strip) {
		t.Fatal("native panel")
	}
	paint(buttonX+10, buttonY-stripY+5, 10, 20)
	if footerVisible(strip) {
		t.Fatal("occupied corner")
	}
	old := menuID.Load()
	defer menuID.Store(old)
	tap := menuTap{id: menuID.Add(1)}
	if !tap.valid(false) || tap.valid(true) {
		t.Fatal("wrong state")
	}
	menuID.Add(1)
	if tap.valid(false) {
		t.Fatal("stale tap")
	}
}
func TestButtonStates(t *testing.T) {
	for label, active := range map[string]bool{"start": false, "stop": true} {
		img := footerImage(active)
		if (img.GrayAt(4, 4).Y == 0) != active {
			t.Fatal(label)
		}
		if os.Getenv("PREVIEW") == "yes" {
			f, err := os.Create("../docs/" + label + ".png")
			if err != nil {
				t.Fatal(err)
			}
			if err = png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

func TestHoldSettings(t *testing.T) {
	for _, running := range []bool{false, true} {
		m := menuTap{id: menuID.Load(), running: running}
		for _, tc := range []struct {
			ms           uint32
			ok, settings bool
		}{{100, true, false}, {780, false, false}, {1000, true, true}, {2200, true, true}, {7500, false, false}} {
			tap, ok := m.released(tc.ms)
			if ok != tc.ok || tap.settings != tc.settings || !tap.valid(running) {
				t.Fatal(tc, tap)
			}
		}
	}
}

func TestLateMenu(t *testing.T) {
	for _, ready := range []int{0, 14, 24} {
		checks, shown := 0, 0
		waitMenu(func() bool { return checks < 35 }, func() bool { checks++; return checks > ready }, func() bool { shown++; return shown == 2 }, func(time.Duration) {})
		if shown != 2 {
			t.Fatal("missed delayed or redrawn toolbar", ready)
		}
	}
	active := true
	waitMenu(func() bool { return active }, func() bool { active = false; return true }, func() bool { t.Fatal("stale button"); return true }, func(time.Duration) {})
}
