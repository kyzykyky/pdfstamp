package main

import (
	"gioui.org/io/key"
	"testing"
	"time"
)

func TestLibraryDates(t *testing.T) {
	now := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)
	var images []Asset
	var docs []layoutInfo
	for i, days := range []int{1, 30, 31, 500} {
		created := now.AddDate(0, 0, -days).UnixNano()
		name := []string{"Штамп 1", "Штамп 2", "Штамп 3", "Архив"}[i]
		images = append(images, Asset{Name: name, Created: created, Used: now.UnixNano() + int64(i)})
		docs = append(docs, layoutInfo{Path: name + ".pdf", Created: created, Updated: now.UnixNano() + int64(i)})
	}
	for period, count := range []int{4, 1, 2, 2, 1} {
		o := libraryOrder{sort: oldestFirst, period: period}
		a := filter(images, "", o, now)
		d := filter(docs, "", o, now)
		if len(a) != count || len(d) != count || a[0].Created != d[0].Created || a[0].Created > a[count-1].Created {
			t.Fatal(period, a, d)
		}
	}
	o := libraryOrder{sort: oldestFirst, period: older30}
	if a := filter(images, "ШТАМП", o, now); len(a) != 1 || a[0].Name != "Штамп 3" {
		t.Fatal(a)
	}
	if d := filter(docs, "штамп", o, now); len(d) != 1 || d[0].Path != "Штамп 3.pdf" {
		t.Fatal(d)
	}
	if filter(docs, "", libraryOrder{sort: newestFirst}, now)[0] != docs[0] || filter(docs, "", libraryOrder{}, now)[0] != docs[3] {
		t.Fatal("modified vs created")
	}
}
func TestOrderBar(t *testing.T) {
	b := newBench(t, 1.25)
	b.open("examples/invoice.pdf")
	created := b.doc.session.created
	b.doc.Page = 1
	if !b.flushLayout() {
		t.Fatal("save")
	}
	b.frame()
	b.click(102, 274)
	if b.orderMenu != 1 {
		t.Fatal("sort menu")
	}
	if b.gpu != nil {
		b.capture("sort-images")
	}
	b.click(100, 458)
	if b.orderMenu != 0 || b.imageOrder.sort != oldestFirst {
		t.Fatal("sort option")
	}
	b.click(224, 275)
	b.click(100, 458)
	if b.imageOrder.period != older30 {
		t.Fatal("filter option")
	}
	b.click(185, 130)
	if !b.showLayouts || b.layoutOrder.period != 0 || b.layouts[0].Created != created || b.layouts[0].Updated < created {
		t.Fatal("layout dates")
	}
	b.click(105, 276)
	b.click(105, 422)
	if b.layoutOrder.sort != newestFirst {
		t.Fatal("layout order")
	}
	b.click(224, 275)
	if b.gpu != nil {
		b.capture("filter-layouts")
	}
	b.pressKey(key.NameEscape, 0)
	if b.orderMenu != 0 {
		t.Fatal("escape")
	}
	b.click(224, 275)
	b.click(105, 386)
	if b.layoutOrder.period != last7 {
		t.Fatal("layout period")
	}
	b.click(62, 130)
	b.click(80, 311)
	if b.imageOrder.period != allDates || b.imageOrder.sort != oldestFirst || b.layoutOrder.period != last7 {
		t.Fatal("independent tabs")
	}
}
