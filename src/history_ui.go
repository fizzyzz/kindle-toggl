package main

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"
)

type journal struct {
	scope            Config
	view             string
	records, confirm []row
	page             int
	selected         map[string]bool
	revision         uint64
}

func (p *panel) reload() {
	p.revision = changes.Load()
	p.records = history(p.dir, p.scope)
	keep := map[string]bool{}
	for _, r := range p.records {
		if p.selected[r.key] && deletable(r) {
			keep[r.key] = true
		}
	}
	p.selected = keep
	if p.page*5 >= len(p.records) {
		p.page = (len(p.records) - 1) / 5
	}
}
func (p *panel) nav(k string) {
	switch k {
	case "history", "stats":
		p.view = k
		p.page = 0
		p.selected = map[string]bool{}
		p.reload()
	case "back":
		p.view = ""
		p.records = nil
		p.selected = nil
		p.confirm = nil
	case "next":
		if (p.page+1)*5 < len(p.records) {
			p.page++
		}
	case "prev":
		if p.page > 0 {
			p.page--
		}
	case "erase":
		p.confirm = nil
		for _, r := range p.records {
			if deletable(r) && p.selected[r.key] {
				p.confirm = append(p.confirm, r)
			}
		}
		if len(p.confirm) > 0 {
			p.view = "confirm"
		} else {
			p.msg = "Выбери сеансы нажатием на строки"
		}
	case "no":
		p.view = "history"
		p.confirm = nil
		p.reload()
	case "yes":
		if p.view != "confirm" || len(p.confirm) == 0 {
			return
		}
		n, err := markRemoval(p.confirm, p.scope)
		if n > 0 {
			select {
			case p.wake <- false:
			default:
			}
		}
		p.msg = fmt.Sprintf("Обработано %d из %d", n, len(p.confirm))
		if err != nil {
			p.msg = err.Error()
		}
		p.confirm = nil
		p.selected = map[string]bool{}
		p.view = "history"
		p.reload()
	default:
		if !strings.HasPrefix(k, "row-") {
			return
		}
		i, err := strconv.Atoi(k[4:])
		if err != nil || i < 0 || i >= len(p.records) {
			return
		}
		r := p.records[i]
		if !deletable(r) {
			if r.state == "К удалению" {
				p.msg = "Удаление ожидает ответа Toggl"
			} else {
				p.msg = "Проверь запись в Toggl вручную"
			}
			return
		}
		if p.selected[r.key] {
			delete(p.selected, r.key)
		} else {
			p.selected[r.key] = true
		}
	}
}
func (p *panel) drawJournal(text func(int, int, string), label func(image.Rectangle, string, int, bool, bool), button func(int, int, int, int, string, string, bool, int), fill func(image.Rectangle, uint8)) {
	right := func(y, n int, s string) { label(image.Rect(535, y, 718, y+50), s, n, true, false) }
	short := func(s string, n int) string {
		r := []rune(s)
		if len(r) > n {
			return string(r[:n-1]) + "…"
		}
		return s
	}
	switch p.view {
	case "confirm":
		text(138, -37, "Удалить сеансы?")
		text(229, -29, fmt.Sprintf("Выбрано: %d", len(p.confirm)))
		var total int64
		for _, r := range p.confirm {
			total += r.q.Record.Duration
		}
		text(294, 27, "Время чтения: "+clock(total))
		if len(p.confirm) == 1 {
			r := p.confirm[0].q.Record
			text(355, 26, short(r.Description, 31))
			text(407, 24, r.Start.Local().Format("02.01.2006   15:04"))
		}
		text(508, 27, "Записи удалятся на Kindle и в Toggl.")
		text(564, 25, "Без Wi-Fi удаление из Toggl пройдёт позже.")
		text(618, 25, "Неотправленные сеансы будут отменены.")
		text(681, -24, "Отменить это действие в плагине нельзя.")
		button(40, 789, 678, 83, "Отмена", "no", true, -27)
		button(40, 898, 678, 83, "Удалить на Kindle и в Toggl", "yes", false, -26)
	case "stats":
		t := stats(p.records, time.Now())
		text(124, -37, "Статистика чтения")
		text(196, 24, fmt.Sprintf("Сеансов: %d    /    Названий: %d", t.count, len(t.titles)))
		for i, name := range []string{"Сегодня", "Последние 7 дней", "За всё время", "Средний сеанс"} {
			avg := int64(0)
			if t.count > 0 {
				avg = t.total / int64(t.count)
			}
			y := 265 + i*66
			text(y, 27, name)
			right(y, -29, clock([]int64{t.today, t.week, t.total, avg}[i]))
		}
		fill(image.Rect(40, 541, 718, 544), 0)
		text(563, -28, "Больше всего времени")
		for i, name := range t.titles {
			if i == 3 {
				break
			}
			y := 627 + i*61
			label(image.Rect(38, y, 525, y+50), short(name, 27), 25, false, false)
			right(y, -25, clock(t.times[name]))
		}
		if t.count == 0 {
			text(638, 25, "Здесь появятся завершённые сеансы.")
		}
		text(828, 22, "По сеансам чтения на этом Kindle")
		button(40, 905, 326, 78, "История", "history", true, 26)
		button(384, 905, 334, 78, "К настройкам", "back", false, 26)
	case "history":
		text(118, -35, "История чтения")
		pages := (len(p.records) + 4) / 5
		if pages > 0 {
			label(image.Rect(437, 120, 718, 175), fmt.Sprintf("Страница %d из %d", p.page+1, pages), 23, true, false)
		}
		hint := p.msg
		if hint == "" {
			hint = "Коснись строки, чтобы выбрать сеанс"
		}
		if len(p.records) == 0 && p.msg == "" {
			hint = "Здесь появятся завершённые сеансы."
		}
		text(173, 23, hint)
		for i := p.page * 5; i < len(p.records) && i < p.page*5+5; i++ {
			r := p.records[i]
			y := 240 + (i%5)*99
			box := image.Rect(40, y, 718, y+98)
			p.keys = append(p.keys, key{box, fmt.Sprintf("row-%d", i)})
			fill(image.Rect(40, y, 718, y+2), 0)
			if deletable(r) {
				mark := image.Rect(44, y+30, 80, y+66)
				fill(mark, 0)
				if !p.selected[r.key] {
					fill(mark.Inset(3), 255)
				} else {
					label(mark, "+", -29, true, true)
				}
			}
			title := r.q.Record.Description
			if title == "" {
				title = "Без названия"
			}
			label(image.Rect(96, y+4, 536, y+49), short(title, 24), -25, false, false)
			label(image.Rect(96, y+48, 714, y+90), r.q.Record.Start.Local().Format("02.01.06   15:04")+"     /     "+r.state, 22, false, false)
			right(y+5, -25, clock(r.q.Record.Duration))
		}
		if pages > 1 {
			w := 330
			if p.page == 0 || p.page == pages-1 {
				w = 678
			}
			if p.page > 0 {
				button(40, 746, w, 64, "Предыдущая страница", "prev", false, 23)
			}
			if p.page+1 < pages {
				button(718-w, 746, w, 64, "Следующая страница", "next", false, 23)
			}
		}
		if len(p.selected) > 0 {
			button(40, 826, 678, 66, fmt.Sprintf("Удалить выбранные (%d)", len(p.selected)), "erase", true, 23)
		}
		button(40, 909, 330, 70, "Статистика", "stats", false, 25)
		button(388, 909, 330, 70, "К настройкам", "back", false, -25)
	}
}
