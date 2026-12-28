// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentKFLookAts map[currentKFInputIdentity]*currentLookAtState

func (a *CurrentActor) bindInputLookAtAt(track *trackBinding, origin *CurrentImport, master int) (bool, error) {
	if track == nil || track.lookAt == nil {
		return true, nil
	}
	id := track.sourceInput
	if id.physical != nil {
		return false, unsupportedCurrent("physical LookAt requires its actual Sequence/palette binder, not descriptor fallback")
	}
	if id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) || id.constructed {
		return false, errors.New("managed LookAt lacks its loaded physical input identity")
	}
	record := &id.file.Records[id.record]
	if record.Type != "NiLookAtInterpolator" || record.LookAt == nil || record.LookAt != track.lookAt {
		return false, errors.New("managed LookAt identity does not select its interpolator")
	}
	state := a.lookAts[id]
	if state == nil {
		input := record.LookAt
		for _, ref := range []int32{input.Target, input.Translation, input.Roll, input.Scale} {
			if ref < -1 || int(ref) >= len(id.file.Records) {
				return false, errors.New("invalid managed LookAt reference")
			}
		}
		if input.Target >= 0 {
			return false, unsupportedCurrent("managed LookAt direct KF target requires its loaded object namespace")
		}
		children := []struct {
			id   int32
			kind string
		}{{input.Translation, "NiPoint3Interpolator"}, {input.Roll, "NiFloatInterpolator"}, {input.Scale, "NiFloatInterpolator"}}
		for _, child := range children {
			if child.id < 0 {
				continue
			}
			if id.file.Records[child.id].Type != child.kind {
				return false, unsupportedCurrent("managed LookAt child %d requires physical %s input", child.id, id.file.Records[child.id].Type)
			}
			childID := currentKFInputIdentity{file: id.file, record: child.id}
			var err error
			if child.kind == "NiPoint3Interpolator" {
				err = a.points.bindIdentity(childID)
			} else {
				err = a.floats.bindIdentity(childID)
			}
			if err != nil {
				return false, err
			}
		}
		state = newCurrentLookAtState(input)
		if a.lookAts == nil {
			a.lookAts = make(currentKFLookAts)
		}
		a.lookAts[id] = state
	}

	if state.target < 0 && state.source.TargetName != "" {
		state.target = origin.tree.Find(master, state.source.TargetName)
	}
	state.bound = true
	return state.target >= 0, nil
}

func (p currentKFLookAts) clone(m *currentAnimationSnapshot) currentKFLookAts {
	if p == nil {
		return nil
	}
	out := make(currentKFLookAts, len(p))
	for id, state := range p {
		if physical := state.physical; physical != nil {
			if physical.lookAt == nil || state != &physical.lookAt.state || id.physical != physical {
				if m.issue == nil {
					m.issue = unsupportedCurrent("LookAt Actor snapshot lost its actual input/state alias")
				}
				continue
			}
			key := m.inputIdentity(id)
			out[key] = &key.physical.lookAt.state
			continue
		}
		copy := *state
		out[id] = &copy
	}
	return out
}
