// SPDX-License-Identifier: MIT
package userprofile

import "fmt"

func (p *Profile) SetGraphicsLevel(level int32) error {
	if p == nil {
		return nil
	}
	p.GraphicsLevel = level
	presets := [...]struct {
		flags                    [6]bool
		render, globe, aa, movie int32
	}{
		{[6]bool{false, false, false, false, false, false}, 0, 0, 1, 0},
		{[6]bool{true, false, false, true, false, false}, 1, 1, 1, 1},
		{[6]bool{true, true, true, true, true, false}, 2, 2, 0, 2},
	}
	if level < 0 || level >= int32(len(presets)) {
		return fmt.Errorf("graphics preset %d has no source-backed row", level)
	}
	row := presets[level]
	for slot, index := range [...]int{0, 5, 6, 7, 9, 10} {
		if index >= len(p.Graphics) {
			return fmt.Errorf("graphics preset %d reaches missing option %d", level, index)
		}
		p.Graphics[index] = row.flags[slot]
	}
	p.Render = row.render
	p.Globe = row.globe
	p.AA = row.aa
	p.Movie = row.movie
	return nil
}
