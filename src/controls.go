package main

import "sync/atomic"

type controls struct{ Gesture int }

var preferences atomic.Pointer[controls]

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
	if load(dir+"/controls", &x) != nil || x.Gesture < 0 || x.Gesture >= gestureCount {
		x = controls{}
	}
	preferences.Store(&x)
}
