// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentKFInputIdentity struct {
	file        *KFFile
	physical    *currentTransformInterpolator
	scalar      *currentScalarInterpolator
	point3      *currentPoint3Interpolator
	current     *InlinePlayback
	record      int32
	constructed bool
	morphTarget uint32
}

type currentKFBools map[currentKFInputIdentity]*currentBoolState

func (p *currentKFBools) bind(track *trackBinding) error {
	if track == nil || track.boolSource == nil {
		return nil
	}
	if track.sourceInput.file == nil || track.sourceInput.record < 0 {
		return errors.New("managed Bool lacks its loaded physical input identity")
	}
	if *p == nil {
		*p = make(currentKFBools)
	}
	if (*p)[track.sourceInput] == nil {
		(*p)[track.sourceInput] = newCurrentBoolState(track.boolSource)
	}
	return nil
}

func (p currentKFBools) sample(track *trackBinding, at float32) (byte, bool, error) {
	if track != nil && track.physicalInput.scalar != nil {
		return p.samplePhysical(track, at)
	}
	if track == nil || track.boolSource == nil {
		return 0, false, errors.New("managed Bool has no bound source")
	}
	state := p[track.sourceInput]
	if state == nil {
		return 0, false, errors.New("managed Bool lacks its physical retained state")
	}
	value, valid, err := state.sample(track.boolSource.keys, at)
	if err != nil || !valid {
		return 0, false, err
	}
	if value {
		return 1, true, nil
	}
	return 0, true, nil
}

func (p currentKFBools) clone() currentKFBools {
	if p == nil {
		return nil
	}
	out := make(currentKFBools, len(p))
	for id, state := range p {
		copy := *state
		out[id] = &copy
	}
	return out
}
