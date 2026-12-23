package main

import "time"

type gesture struct {
	x, y, maxX, maxY, slot, n            int
	down, bad, mt, frame, explicit, lift bool
	top                                  bool
	start, last                          time.Duration
}

func (g *gesture) inside() bool {
	return g.x >= g.maxX*34/100 && g.x <= g.maxX*66/100 && g.y >= 0 && g.y <= g.maxY*12/100
}
func (g *gesture) feed(t, k, v int, now time.Duration) string {
	switch t {
	case 1:
		if k == 330 {
			g.explicit = true
			g.lift = v == 0
			if v != 0 {
				g.frame = true
			}
		}
	case 3:
		switch k {
		case 47:
			g.slot = v
		case 57:
			if g.slot != 0 {
				if v >= 0 {
					g.bad = true
				}
				return ""
			}
			g.explicit = true
			g.lift = v < 0
			if v >= 0 {
				g.frame = true
			}
		case 53, 54:
			if g.slot != 0 {
				g.bad = true
				return ""
			}
			g.mt = true
			g.frame = true
			if k == 53 {
				g.x = v
			} else {
				g.y = v
			}
		case 0, 1:
			if !g.mt {
				g.frame = true
				if k == 0 {
					g.x = v
				} else {
					g.y = v
				}
			}
		case 24:
			if !g.mt && !g.explicit && v == 0 {
				g.lift = true
			}
		}
	case 0:
		if k == 3 {
			*g = gesture{maxX: g.maxX, maxY: g.maxY, x: -1, y: -1}
			return ""
		}
		if k != 0 {
			return ""
		}
		up := g.lift || (!g.explicit && !g.frame)
		frame := g.frame
		g.frame = false
		g.lift = false
		if !up {
			if frame && !g.down {
				g.start = now
				g.down = true
				g.top = g.y >= 0 && g.y <= g.maxY*15/100
			}
			if g.y > g.maxY*15/100 {
				g.top = false
			}
			if g.down && !g.inside() {
				g.bad = true
			}
			return ""
		}
		if !g.down {
			g.bad = false
			return ""
		}
		elapsed := now - g.start
		if g.top && elapsed >= 0 && elapsed <= 380*time.Millisecond && !g.inside() {
			g.down = false
			g.bad = false
			g.n = 0
			return "menu"
		}
		ok := !g.bad && g.inside()
		g.down = false
		g.bad = false
		if !ok || elapsed < 0 || elapsed > 380*time.Millisecond {
			g.n = 0
			if ok && elapsed >= 750*time.Millisecond && elapsed < 4*time.Second {
				if current().Gesture == 2 && elapsed >= 1200*time.Millisecond {
					return "toggle"
				}
				return "status"
			}
			return ""
		}
		if now-g.last > 560*time.Millisecond || now <= g.last {
			g.n = 0
		}
		g.last = now
		g.n++
		mode := current().Gesture
		if mode == 2 {
			g.n = 0
			return "menu"
		}
		if g.n >= 3-mode {
			g.n = 0
			return "toggle"
		}
		return "menu"
	}
	return ""
}
