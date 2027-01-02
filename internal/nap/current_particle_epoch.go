// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"slices"
)

func (i *CurrentImport) AlignInitialParticleTime(record int32, src *NIFParticleData, active []NIFParticleDescription, at float32) {
	if i == nil || i.extensionReport == nil || i.rig == nil || src == nil || src.Legacy || src.Mesh != nil ||
		src.Added != 0 || src.Active != src.Base || src.Active == 0 || int(src.Active) != len(active) ||
		len(src.Descriptions) < len(active) || at < 0 || !finite32(at) {
		return
	}
	last := src.Descriptions[0].LastUpdate
	if last <= at || !finite32(last) || &active[0] == &src.Descriptions[0] ||
		!slices.Equal(active, src.Descriptions[:len(active)]) {
		return
	}
	for _, d := range active {
		if d.LastUpdate != last {
			return
		}
	}
	for j := range active {
		active[j].LastUpdate = at
	}
	i.extensionReport(fmt.Sprintf("Bonasus extension: %q particle system #%d aligned initial time %g to %g for %d active particles",
		i.rig.sourcePath, record, last, at, len(active)))
}
