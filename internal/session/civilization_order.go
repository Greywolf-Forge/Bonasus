// SPDX-License-Identifier: MIT
package session

import (
	"slices"
	"unicode/utf16"
)

type civilizationEntry struct {
	id    int
	label string
}

func orderCivilizations(rows []civilizationEntry) {
	keys := make(map[string][]uint16, len(rows))
	for _, row := range rows {
		keys[row.label] = utf16.Encode([]rune(row.label))
	}
	slices.SortStableFunc(rows, func(a, b civilizationEntry) int {
		return slices.Compare(keys[a.label], keys[b.label])
	})
}
