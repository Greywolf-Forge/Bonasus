// SPDX-License-Identifier: MIT
package main

import (
	"os"
	"strings"
)

func polishDesktop() bool {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if loc := os.Getenv(key); loc != "" {
			base, _, _ := strings.Cut(loc, ".")
			base, _, _ = strings.Cut(base, "_")
			return strings.EqualFold(base, "pl")
		}
	}
	return false
}
