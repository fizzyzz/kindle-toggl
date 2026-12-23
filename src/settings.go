package main

import (
	"fmt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"sync/atomic"
)

var previewID atomic.Uint32
var syncRevision atomic.Uint64

type key struct {
	box   image.Rectangle
	value string
}
type panel struct {
	journal
	lastResult       uint64
	dir, msg, status string
	count            int

	keys          []key
	wake          chan<- bool
	fonts         map[int]font.Face
	regular, bold *opentype.Font
}

func (p *panel) tap(k string) bool {
	p.msg = ""
	if p.view != "" || k == "history" || k == "stats" {
		p.nav(k)
		return false
	}
	switch k {
	case "15", "30", "60":
		for i, v := range seconds {
			if fmt.Sprint(v) == k {
				p.setDisplay(i)
				break
			}
		}
	case "close":
		return true
	case "sync":
		select {
		case p.wake <- true:
			p.msg = "Проверяю связь…"
		default:
			p.msg = "Проверка уже запущена"
		}
	}
	return false
}
func (p *panel) refresh() bool {
	var s string
	load(p.dir+"/status", &s)
	switch s {
	case "Toggl connected":
		s = "Toggl подключён"
	case "Synced", "Up to date":
		s = "Синхронизировано"
	case "Check Wi-Fi / clock":
		s = "Проверь Wi-Fi и время"
	case "":
		s = "Проверка связи…"
	}
	n := len(queue(p.dir))
	updated := (p.view == "history" || p.view == "stats") && p.revision != changes.Load()
	if updated {
		p.reload()
	}
	if result := syncRevision.Load(); result != p.lastResult {
		p.lastResult = result
		updated = true
	}
	if !updated && n == p.count && s == p.status {
		return false
	}
	p.status = s
	p.count = n
	return true
}
func (p *panel) face(size int) font.Face {
	if p.fonts == nil {
		p.fonts = map[int]font.Face{}
		p.regular, _ = opentype.Parse(goregular.TTF)
		p.bold, _ = opentype.Parse(gobold.TTF)
	}
	if f := p.fonts[size]; f != nil {
		return f
	}
	f := p.regular
	i := size
	if size < 0 {
		f = p.bold
		i = -size
	}
	face, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(i), DPI: 72, Hinting: font.HintingFull})
	p.fonts[size] = face
	return face
}

func (p *panel) render() *image.Gray {
	p.keys = nil
	img := image.NewGray(image.Rect(0, 0, 758, 1024))
	fill := func(r image.Rectangle, c uint8) {
		draw.Draw(img, r, image.NewUniform(color.Gray{c}), image.Point{}, draw.Src)
	}
	fill(img.Bounds(), 255)
	label := func(r image.Rectangle, s string, n int, center, reverse bool) {
		f := p.face(n)
		fg := image.Black
		if reverse {
			fg = image.White
		}
		d := font.Drawer{Dst: img, Src: fg, Face: f}
		for d.MeasureString(s).Ceil() > r.Dx()-6 && len([]rune(s)) > 1 {
			s = string([]rune(s)[1:])
		}
		x := r.Min.X + 3
		if center {
			x = r.Min.X + (r.Dx()-d.MeasureString(s).Ceil())/2
		}
		m := f.Metrics()
		d.Dot = fixed.P(x, r.Min.Y+(r.Dy()+m.Ascent.Ceil()-m.Descent.Ceil())/2)
		d.DrawString(s)
	}
	text := func(y, n int, s string) { label(image.Rect(38, y, 722, y+54), s, n, false, false) }
	button := func(x, y, w, h int, s, k string, dark bool, n int) {
		r := image.Rect(x, y, x+w, y+h)
		fill(r, 0)
		if !dark {
			fill(r.Inset(2), 255)
		}
		label(r, s, n, true, dark)
		p.keys = append(p.keys, key{r, k})
	}
	text(26, -29, "TOGGL   /   Reading")
	fill(image.Rect(40, 100, 718, 104), 0)
	if p.view != "" {
		p.drawJournal(text, label, button, fill)
		return img
	}
	text(132, -38, "Настройки чтения")
	text(221, -27, p.status)
	if p.count == 0 {
		text(277, 25, "Нет изменений для отправки")
	} else {
		text(277, 25, fmt.Sprintf("Ожидают отправки: %d", p.count))
	}
	text(331, 23, "Автопроверка каждые 10 минут при активном Wi-Fi")
	button(40, 411, 678, 86, "Синхронизировать", "sync", true, -27)
	button(40, 520, 330, 86, "История", "history", false, -26)
	button(388, 520, 330, 86, "Статистика", "stats", false, -26)
	fill(image.Rect(40, 646, 718, 648), 0)
	text(668, -26, "Время показа таймера")
	selected := seconds[current().Display]
	for i, v := range []int{15, 30, 60} {
		button(40+232*i, 738, 214, 78, fmt.Sprintf("%d с", v), fmt.Sprint(v), v == selected, -27)
	}
	label(image.Rect(40, 823, 718, 894), p.msg, 23, true, false)
	button(40, 902, 678, 80, "Закрыть", "close", false, 27)
	return img
}
