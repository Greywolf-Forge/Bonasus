// SPDX-License-Identifier: MIT
package presentation

import "strings"

func finishClock(s string, force24, alarm bool) string {
	if force24 {
		s, _, _ = strings.Cut(s, "P")
	}
	if alarm {
		s = "*" + s
	}
	return s
}
