// SPDX-License-Identifier: MIT
package nap

import "slices"

func (p *CurrentPixelData) Layout() (NIFPixelData, error) {
	if err := p.valid(); err != nil {
		return NIFPixelData{}, err
	}
	value := p.value
	value.Pixels = nil
	value.MipMaps = slices.Clone(value.MipMaps)
	return value, nil
}
