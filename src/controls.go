package main

import "sync/atomic"

type controls struct{ Gesture, Display int }

var preferences atomic.Pointer[controls]
var seconds = [...]int{30, 60, 15}

// Keep the previously saved shortcut as a fallback for unsupported menus.
const gestureCount = 3

func current() controls {
	if x := preferences.Load(); x != nil {
		return *x
	}
	return controls{}
}
func loadControls(dir string) {
	var x controls
	if load(dir+"/controls", &x) != nil || x.Gesture < 0 || x.Gesture >= gestureCount || x.Display < 0 || x.Display >= len(seconds) {
		x = controls{}
	}
	preferences.Store(&x)
}
func (p *panel) setDisplay(index int) {
	x := current()
	if index < 0 || index >= len(seconds) || x.Display == index {
		return
	}
	x.Display = index
	if save(p.dir+"/controls", x) != nil {
		p.msg = "Ошибка сохранения"
		return
	}
	preferences.Store(&x)
	p.msg = "Сохранено"
}
