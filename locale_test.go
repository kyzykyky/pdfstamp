package main

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestLocaleSelection(t *testing.T) {
	for _, tc := range []struct {
		preferences []string
		want        *catalog
	}{
		{nil, &russian},
		{[]string{"", "C", "POSIX", "und", "unrecognized"}, &russian},
		{[]string{"kk-KZ", "de-DE"}, &russian},
		{[]string{"RU_RU.UTF-8", "en-US"}, &russian},
		{[]string{"en", "ru-RU"}, &english},
		{[]string{"en-GB"}, &english},
		{[]string{"enough"}, &russian},
		{[]string{"fr", "EN_US.UTF-8@variant", "ru"}, &english},
		{[]string{"de-DE", "ru-KZ", "en-CA"}, &russian},
	} {
		if catalogFor(tc.preferences) != tc.want {
			t.Errorf("incorrect language for %q", tc.preferences)
		}
	}
	t.Setenv("PDFSTAMP_LANG", "en-US")
	if loadCatalog() != &english {
		t.Error("English override")
	}
	t.Setenv("PDFSTAMP_LANG", "ru")
	if loadCatalog() != &russian {
		t.Error("Russian override")
	}
	t.Setenv("PDFSTAMP_LANG", "")
	if loadCatalog() != catalogFor(systemLanguages()) {
		t.Error("system preferences")
	}
}

func TestCatalogParity(t *testing.T) {
	ru, en := reflect.ValueOf(russian), reflect.ValueOf(english)
	format := regexp.MustCompile(`%([.0-9]*[a-zA-Z%])`)
	for i := 0; i < ru.NumField(); i++ {
		a, b := ru.Field(i).String(), en.Field(i).String()
		field := ru.Type().Field(i).Name
		if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" || strings.ContainsFunc(b, func(r rune) bool { return unicode.In(r, unicode.Cyrillic) }) {
			t.Errorf("missing translation of %s", field)
		}
		if !slices.Equal(format.FindAllString(a, -1), format.FindAllString(b, -1)) {
			t.Errorf("format arguments differ for %s", field)
		}
	}
	t.Logf("%d pairs, current Open button: %q", ru.NumField(), tr.openFile)
}
