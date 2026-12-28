// SPDX-License-Identifier: MIT
package nap

func rebaseSnapshotScalarTrack(source, copy *trackBinding) {
	old, next := source.physicalInput.scalar, copy.physicalInput.scalar
	if old == nil || next == nil {
		return
	}
	var oldKeys, newKeys *KFTrack
	if old.data.data != nil {
		oldKeys = &old.data.data.track
	}
	if next.data.data != nil {
		newKeys = &next.data.data.track
	}
	if source.boolSource != nil {
		view := *source.boolSource
		if view.keys == oldKeys {
			view.keys = newKeys
		}
		copy.boolSource = &view
	}
	if source.scalar != nil {
		view := *source.scalar
		if view.source == &old.wire {
			view.source = &next.wire
		}
		if view.keys == oldKeys {
			view.keys = newKeys
		}
		copy.scalar = &view
	}
}
