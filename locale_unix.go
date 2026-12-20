//go:build !windows && (!darwin || !cgo)

package main

import (
	"os"
	"strings"
)

func systemLanguages() []string {
	// LC_ALL overrides the message locale. LANGUAGE can specify a list
	// of preferred translations, except under the C/POSIX locale.
	var locale string
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale = strings.TrimSpace(os.Getenv(key)); locale != "" {
			break
		}
	}
	if locale == "C" || locale == "POSIX" {
		return nil
	}
	return append(strings.Split(os.Getenv("LANGUAGE"), ":"), locale)
}
