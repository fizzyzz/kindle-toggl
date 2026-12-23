package main

import (
	"image"
	"image/png"
	"os"
	"testing"
)

func TestWindow(t *testing.T) {
	ch := make(chan bool, 1)
	p := panel{dir: t.TempDir(), status: "Toggl подключён", wake: ch}
	name := "main"
	img := p.render()
	if os.Getenv("PREVIEW") == "yes" {
		f, _ := os.Create("../docs/" + name + ".png")
		png.Encode(f, img)
		f.Close()
	}
	for i, k := range p.keys {
		if !k.box.In(image.Rect(0, 0, 758, 1024)) {
			t.Fatal(k)
		}
		for _, l := range p.keys[:i] {
			if k.box.Overlaps(l.box) {
				t.Fatal(k)
			}
		}
	}
	want := map[string]bool{"history": true, "stats": true, "15": true, "30": true, "60": true, "sync": true, "close": true}
	for _, k := range p.keys {
		if !want[k.value] {
			t.Fatal(k.value)
		}
		delete(want, k.value)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	p.tap("sync")
	if !<-ch {
		t.Fatal("sync")
	}
}

func TestManualClose(t *testing.T) {
	p := panel{dir: t.TempDir()}
	p.render()
	for _, k := range p.keys {
		if image.Pt(380, 940).In(k.box) && k.value == "close" && p.tap(k.value) {
			return
		}
	}
	t.Fatal("Close button missing")
}
