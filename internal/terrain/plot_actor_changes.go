// SPDX-License-Identifier: MIT
package terrain

import "bonasusx5/internal/nap"

type PlotActorChanges struct {
	Incarnation        uint32
	Serial, Generation uint64
	Publication        *PlotCurrent
	Changes            []*nap.CurrentActorGraphChange
}
