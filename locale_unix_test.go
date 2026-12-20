//go:build !windows && (!darwin || !cgo)

package main

import "testing"

func TestUnixLocaleOrder(t *testing.T) {
	t.Setenv("PDFSTAMP_LANG", "")
	t.Setenv("LANGUAGE", "")
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LC_ALL", "")
	if loadCatalog() != &english {
		t.Error("LANG")
	}
	t.Setenv("LC_MESSAGES", "ru_RU")
	if loadCatalog() != &russian {
		t.Error("LC_MESSAGES")
	}
	t.Setenv("LC_ALL", "en_GB.UTF-8")
	if loadCatalog() != &english {
		t.Error("LC_ALL")
	}
	t.Setenv("LANGUAGE", "fr:ru:en")
	if loadCatalog() != &russian {
		t.Error("LANGUAGE list")
	}
	t.Setenv("LANGUAGE", "en")
	t.Setenv("LC_ALL", "C")
	if loadCatalog() != &russian {
		t.Error("C locale")
	}
}
