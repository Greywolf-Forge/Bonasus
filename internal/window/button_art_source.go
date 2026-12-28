// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strconv"
	"strings"
)

type buttonArtSource struct {
	Path        string
	Atlas       bool
	Column, Row uint64
}

func selectButtonArtSource(spec string) (buttonArtSource, error) {
	if !strings.HasPrefix(spec, ",") {
		return buttonArtSource{Path: spec}, nil
	}
	fields := strings.Split(spec, ",")
	if len(fields) == 2 && fields[1] != "" {

		return buttonArtSource{Path: fields[1]}, nil
	}
	if len(fields) != 5 || fields[2] == "" {
		return buttonArtSource{}, fmt.Errorf("invalid button art descriptor %q", spec)
	}
	col, colErr := strconv.ParseUint(fields[3], 10, 32)
	row, rowErr := strconv.ParseUint(fields[4], 10, 32)
	if colErr != nil || rowErr != nil || col == 0 || row == 0 {
		return buttonArtSource{}, fmt.Errorf("invalid atlas cell in %q", spec)
	}
	return buttonArtSource{Path: fields[2], Atlas: true, Column: col, Row: row}, nil
}
