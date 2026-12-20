package main

import (
	"os"
	"strings"

	"golang.org/x/text/language"
)

// Select the catalog once, before any windows or conversion workers start.
// The override also lets us test both interfaces without changing the OS.
var tr = loadCatalog()

func loadCatalog() *catalog {
	if override := strings.TrimSpace(os.Getenv("PDFSTAMP_LANG")); override != "" {
		return catalogFor([]string{override})
	}
	return catalogFor(systemLanguages())
}

func catalogFor(preferences []string) *catalog {
	for _, name := range preferences {
		// POSIX locales can include a codeset and a modifier (en_GB.UTF-8@...).
		name, _, _ = strings.Cut(strings.TrimSpace(name), ".")
		name, _, _ = strings.Cut(name, "@")
		tag, err := language.Parse(strings.ReplaceAll(name, "_", "-"))
		if err != nil {
			continue
		}
		base, _, _ := tag.Raw()
		switch base.String() {
		case "en":
			return &english
		case "ru":
			return &russian
		}
	}
	return &russian
}
