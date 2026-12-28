// SPDX-License-Identifier: MIT
package terrain

import "errors"

type PlotRetirement struct {
	Incarnation        uint32
	Serial, Generation uint64
}

func (b *PlotBody) PublishLayout(layout *PlotLayout) error {
	if b == nil {
		return errors.New("Plot publication has no BODY")
	}
	if b.Published == layout {
		return nil
	}
	if b.Generation == ^uint64(0) {
		return errors.New("Plot publication generation exhausted")
	}
	b.Generation++
	b.Published = layout
	return nil
}
