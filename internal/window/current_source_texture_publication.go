// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func currentSourceTextureInPublication(observed, publication *nap.CurrentSourceTextureObservation) *nap.CurrentSourceTextureObservation {
	if observed != nil && publication != nil && observed.SameSource(publication) {
		return publication
	}
	return observed
}
