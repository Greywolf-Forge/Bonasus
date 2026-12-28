// SPDX-License-Identifier: MIT
package nap

type CurrentFogPropertyState struct {
	Flags, FlagsKnown uint16
	Depth             float32
	Color             NIFVec3
}

type currentFogPropertyBinding struct {
	observed bool
	ref      currentUnitPropertyRef
	owner    *plotCurrentAV
	state    *currentPropertyState
}

func currentFogPropertyBindingOf(node *plotCurrentAV) currentFogPropertyBinding {
	if node == nil || node.unitProperties == nil {
		return currentFogPropertyBinding{}
	}
	properties := node.unitProperties
	if !properties.prepared || !properties.fogObserved || properties.retired {
		return currentFogPropertyBinding{}
	}
	out := currentFogPropertyBinding{observed: true, ref: properties.reached(unitFog)}
	if !node.effectSnapshot {
		out.owner = node
		if node.geometryProperties != nil {
			out.state = node.geometryProperties.value
		}
	}
	return out
}

func (s *RestShape) CurrentFogProperty() (value CurrentFogPropertyState, present bool, err error) {
	if s == nil || !s.currentFog.observed {
		return value, false, unsupportedCurrent("Fog draw has no reached physical Properties observation")
	}
	binding := s.currentFog
	if node := binding.owner; node != nil {
		life := node.effectLifetime
		if node.effectSnapshot || node.replaced || node.record == nil || node.geometry == nil ||
			life == nil || life.terminal || life.retired {
			return value, false, unsupportedCurrent("Fog draw has no live physical Geometry owner")
		}
		properties := node.unitProperties
		if properties == nil || !properties.physical || !properties.prepared || !properties.fogObserved || properties.retired {
			return value, false, unsupportedCurrent("Fog draw property projection is no longer live")
		}
		slot := node.geometryProperties
		state := binding.state
		if slot == nil || slot.released || slot.pendingRetain || state == nil ||
			slot.value != state || state.terminal || state.retired || state.references == 0 {
			return value, false, unsupportedCurrent("Fog draw Geometry AC binding is stale or unfinished")
		}
		fog := &state.slots[2]
		if fog.pendingRetain || fog.ref != binding.ref || properties.reached(unitFog) != binding.ref {
			return value, false, unsupportedCurrent("Fog draw slot2 no longer matches its reached surface")
		}
		if !binding.ref.present() {
			return value, false, nil
		}
		physical := binding.ref.physicalProperty()
		if physical == nil || physical.kind != "NiFogProperty" || physical.terminal || physical.retired {
			return value, false, unsupportedCurrent("Fog draw slot2 has no live typed NiFogProperty")
		}
		return CurrentFogPropertyState{Flags: physical.flags, FlagsKnown: physical.flagsKnown,
			Depth: physical.fogDepth, Color: physical.fogColor}, true, nil
	}

	if binding.state != nil || binding.ref.physicalProperty() != nil || binding.ref.generated != nil {
		return value, false, unsupportedCurrent("frozen Fog draw exported a physical binding")
	}
	if !binding.ref.present() {
		return value, false, nil
	}
	observation := binding.ref.observation
	if observation == nil || observation.kind != "NiFogProperty" {
		return value, false, unsupportedCurrent("frozen Fog draw has no typed property memo value")
	}
	return CurrentFogPropertyState{Flags: observation.flags, FlagsKnown: observation.flagsKnown,
		Depth: observation.fogDepth, Color: observation.fogColor}, true, nil
}
