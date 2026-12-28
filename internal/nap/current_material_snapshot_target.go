// SPDX-License-Identifier: MIT
package nap

func snapshotMaterialTarget(ref *currentUnitPropertyRef, tree *CurrentTree) (*NIFMaterialPropertyRaw, error) {
	if ref == nil || ref.origin == nil || ref.origin.tree != tree || ref.generated != nil ||
		ref.propertyPointer != nil || ref.texturingPointer != nil || ref.observation != nil ||
		ref.controllerObservation != nil || ref.controllerObserved {
		return nil, unsupportedCurrent("snapshot Alpha reached a foreign or physical Property target")
	}
	material, err := ref.material()
	if err != nil || material == nil || material.current != nil {
		return nil, unsupportedCurrent("snapshot Alpha target has no detached existing Material bank")
	}
	return material, nil
}

func rebaseSnapshotMaterialTarget(old, next *currentTimeController, source, target *CurrentTree, origins map[*CurrentImport]*CurrentImport) {
	next.propertySnapshot = nil
	if old.life.snapshot {
		ref := old.propertySnapshot
		if _, err := snapshotMaterialTarget(ref, source); err != nil {
			return
		}
		copy := origins[ref.origin]
		if copy == nil {
			return
		}
		candidate := &currentUnitPropertyRef{origin: copy, record: ref.record}
		if _, err := snapshotMaterialTarget(candidate, target); err == nil {
			next.propertySnapshot = candidate
		}
		return
	}
	property := old.propertyTarget
	if property == nil || property.terminal || property.retired || property.kind != "NiMaterialProperty" || property.material == nil {
		return
	}
	for _, origin := range source.imports {
		copy := origins[origin]
		if origin.controls == nil || origin.controls.Pose == nil || copy == nil {
			continue
		}
		for record, material := range origin.controls.Pose.materials {
			if material != property.material {
				continue
			}
			candidate := &currentUnitPropertyRef{origin: copy, record: record}
			if _, err := snapshotMaterialTarget(candidate, target); err != nil {
				continue
			}
			if next.propertySnapshot != nil {

				next.propertySnapshot = nil
				return
			}
			next.propertySnapshot = candidate
		}
	}
}
