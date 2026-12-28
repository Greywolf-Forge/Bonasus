// SPDX-License-Identifier: MIT
package gfc

import "errors"

func (m *minimapCameraState) storeInitializationWords(
	rect *ffontCompanionRectangle, axis0, axis4 uint32, depth float32,
) error {
	if m == nil || rect == nil {
		return errors.New("minimap initialization lacks its actual child or rectangle")
	}

	words := *rect
	m.rect4C[0] = words[0]
	m.rect4C[1] = words[1]
	m.rect4C[2] = words[2]
	m.axis0 = axis0
	m.rect4C[3] = words[3]
	m.rectFlags5C = [4]byte{}
	m.axis4 = axis4
	m.depth8 = depth
	m.initialWordsKnown = true
	return nil
}
