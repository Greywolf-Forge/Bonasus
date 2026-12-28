// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *currentTransformInterpolator) bindTransformPlayback(playback *InlinePlayback, ch *inlineChannel) error {
	if ch == nil || ch.transformInput == nil {

		return nil
	}
	if p == nil || !p.loaded || p.life.terminal || p.life.snapshot || playback == nil {
		return unsupportedCurrent("physical Transform sampler lacks its live loaded input/playback")
	}
	if ch.transformInput.constructed || int(ch.transformInput.record) != p.record {
		return unsupportedCurrent("physical Transform sampler does not name this serialized input")
	}
	if p.sampled == nil {
		state := playback.transforms[int32(p.record)]
		if state == nil || state.source != ch.transformInput {
			return errors.New("physical Transform sampler has no existing prepared body")
		}
		if state.last != currentBlendUnset || state.keys != ([3]int{}) {
			return unsupportedCurrent("physical Transform sampler admission follows an unowned Update")
		}
		state.value, state.last = p.value.Pose, p.last
		for j, key := range p.keys {
			state.keys[j] = int(key)
		}
		state.source = currentTransformSourceForData(state.source, p.data)
		if state.xyz != nil && p.data != nil {
			if p.data.xyz == nil {
				p.data.xyz = state.xyz
			}
			state.xyz = p.data.xyz
			state.source.xyz = state.xyz.source
		}
		p.sampled = state
	}
	p.rebindTransformPlayback(playback, ch)
	return nil
}

func (p *currentTransformInterpolator) rebindTransformPlayback(playback *InlinePlayback, ch *inlineChannel) {
	if p == nil || p.sampled == nil || playback == nil || ch == nil {
		return
	}
	if playback.transforms == nil {
		playback.transforms = make(map[int32]*currentTransformState)
	}

	playback.transforms[p.sampled.source.record] = p.sampled
	ch.transformInput = p.sampled.source
}

func (p *currentTransformInterpolator) retainedTransformPose() KFTransform {
	if p.sampled != nil {
		return p.sampled.value
	}
	return p.value.Pose
}
func (p *currentTransformInterpolator) retainedTransformKeys() [3]uint32 {
	if p.sampled == nil {
		return p.keys
	}
	var keys [3]uint32
	for j, key := range p.sampled.keys {
		keys[j] = uint32(key)
	}
	return keys
}

func (p *currentTransformInterpolator) copyTransformSampler(source *currentTransformInterpolator) {
	if source.sampled == nil {
		return
	}
	state := *source.sampled
	state.value, state.last = p.value.Pose, p.last
	for j, key := range p.keys {
		state.keys[j] = int(key)
	}
	p.sampled = &state
}

func (p *currentTransformInterpolator) snapshotTransformSampler(source *currentTransformInterpolator, animation *currentAnimationSnapshot) {
	if source.sampled == nil {
		return
	}
	state := *source.sampled
	state.xyz = animation.xyz.clone(source.sampled.xyz)
	state.compact = source.sampled.compact.snapshot(animation.compacts)
	if source.compact != nil {
		if state.source != nil {
			view := *state.source
			view.compact = p.compact
			state.source = &view
		}
	} else {
		state.source = currentTransformSourceForData(state.source, p.data)
		if p.data != nil && p.data.xyz != nil {
			state.xyz = p.data.xyz
			state.source.xyz = state.xyz.source
		}
	}
	p.sampled = &state
}

func currentTransformSourceForData(source *currentTransformSource, data *currentTransformData) *currentTransformSource {
	if source == nil {
		return nil
	}
	view := *source
	view.data = nil
	if data != nil {
		view.data = &data.value
		if data.prepared != nil && data.prepared.physical != nil {
			loaded := data.prepared
			view.loadedData = loaded
			view.translation, view.rotation, view.xyz, view.scale = loaded.translation, loaded.rotation, loaded.xyz, loaded.scale
			view.translationIssue, view.rotationIssue, view.scaleIssue = loaded.translationIssue, loaded.rotationIssue, loaded.scaleIssue
			return &view
		}
		if source.translation != nil {
			translation := *source.translation
			translation.keys = &data.value.Translation
			view.translation = &translation
		}
		if source.scale != nil {
			scale := *source.scale
			scale.keys = &data.value.Scale
			view.scale = &scale
		}
	}
	return &view
}
