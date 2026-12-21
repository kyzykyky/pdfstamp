package main

import (
	"fmt"
	"gioui.org/io/key"
	"gioui.org/layout"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	recentFirst = iota
	byName
	newestFirst
	oldestFirst
	mostUsed
)
const (
	allDates = iota
	last7
	last30
	older30
	olderYear
)

type libraryOrder struct{ sort, period int }

func (o libraryOrder) cutoff(now time.Time) int64 {
	switch o.period {
	case last7:
		return now.AddDate(0, 0, -7).UnixNano()
	case last30, older30:
		return now.AddDate(0, 0, -30).UnixNano()
	case olderYear:
		return now.AddDate(-1, 0, 0).UnixNano()
	}
	return 0
}

type libraryEntry interface {
	libraryFields() (string, int64, int64, int)
}

func (a Asset) libraryFields() (string, int64, int64, int) {
	return a.Name, a.Created, max(a.Created, a.Used), a.Count
}
func (l layoutInfo) libraryFields() (string, int64, int64, int) {
	return filepath.Base(l.Path), l.Created, l.Updated, 0
}

func filter[T libraryEntry](all []T, q string, o libraryOrder, now time.Time) []T {
	q = strings.ToLower(strings.TrimSpace(q))
	cutoff := o.cutoff(now)
	var out []T
	for _, item := range all {
		name, created, _, _ := item.libraryFields()
		if (o.period == last7 || o.period == last30) && created < cutoff {
			continue
		}
		if (o.period == older30 || o.period == olderYear) && created >= cutoff {
			continue
		}
		if strings.Contains(strings.ToLower(name), q) {
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, ac, ar, au := out[i].libraryFields()
		b, bc, br, bu := out[j].libraryFields()
		switch o.sort {
		case byName:
			return strings.ToLower(a) < strings.ToLower(b)
		case newestFirst:
			return ac > bc
		case oldestFirst:
			return ac < bc
		case mostUsed:
			if au != bu {
				return au > bu
			}
		}
		return ar > br
	})
	return out
}
func (u *UI) orderOptions() (*libraryOrder, []string, []string) {
	o := &u.imageOrder
	labels := []string{tr.recent, tr.byName, tr.byDate, tr.oldest, tr.byUsage}
	if u.showLayouts {
		o = &u.layoutOrder
		labels = labels[:4]
		labels[0] = tr.updatedFirst
	}
	return o, labels, []string{tr.allTime, tr.lastWeek, tr.lastMonth, tr.olderMonth, tr.olderYear}
}
func (u *UI) resetScroll() {
	if u.showLayouts {
		u.layoutList.Position = layout.Position{}
	} else {
		u.list.Position = layout.Position{}
	}
}
func (u *UI) orderBar(s surface) float64 {
	o, labels, ages := u.orderOptions()
	if s.button("sortMenu", 16, 195, 184, 32, labels[o.sort], iSort, light) {
		u.orderMenu = 1
	}
	if s.button("periodMenu", 206, 195, 36, 32, "", iFilter, sel(o.period != allDates)) {
		u.orderMenu = 2
	}
	if o.period == allDates {
		return 240
	}
	if s.button("clearPeriod", 16, 233, 226, 30, ages[o.period], iClose, chosen) {
		o.period = allDates
		u.resetScroll()
	}
	return 274
}
func (u *UI) orderPopup(s surface) {
	o, labels, periods := u.orderOptions()
	title, selected := tr.sortTitle, &o.sort
	if u.orderMenu == 2 {
		title, selected, labels = tr.addedPeriod, &o.period, periods
	}
	menu := u.orderMenu
	tag := &u.orderMenu
	defer s.popoverArea(tag).Pop()
	x, y, w, h := 12., 296., 234., 48.+float64(len(labels))*36
	y = min(y, s.h-h-10)
	s.tourPanel(x, y, w, h)
	s.label(x+16, y+5, w-32, 30, 13, title, muted, true)
	for i, label := range labels {
		icon := iCheck
		if i != *selected {
			icon = nil
		}
		if s.button(fmt.Sprintf("listOption%d_%d", menu, i), x+9, y+38+36*float64(i), w-18, 33, label, icon, sel(i == *selected)) {
			*selected = i
			u.orderMenu = 0
			u.resetScroll()
		}
	}
	if s.outsidePopover(tag, x, y, w, h) || pressed(s, key.NameEscape, 0) {
		u.orderMenu = 0
		u.wake()
	}
}
