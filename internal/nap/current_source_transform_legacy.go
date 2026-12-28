// SPDX-License-Identifier: MIT
package nap

import "errors"

func isCurrentLegacyTransformSourceVersion(version uint32) bool {
	return version == 0x04020100 || version == 0x04020200 || isCurrentLegacyKFSourceVersion(version)
}

func (s *currentSourceStream) loadLegacyDataController(r *kfReader, c *currentTimeController) (*KFController, error) {
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, err
	}
	wire.Data = r.refRole("controller-data")
	if r.err != nil {
		return nil, r.err
	}
	c.clock.Data = wire.Data
	*c.state = newInlineState(c.clock)
	c.loaded = true
	return wire, nil
}

func (s *currentSourceStream) linkLegacyTransformController(c *currentTimeController) error {
	var data *currentTransformData
	if c.clock.Data >= 0 {
		if int(c.clock.Data) >= len(s.records) {
			return errors.New("SOURCE legacy Transform Data is outside its table")
		}
		data = s.records[c.clock.Data].transformData
		if data == nil || !data.loaded || data.life.terminal {
			return unsupportedCurrent("SOURCE legacy Transform Link requires its live loaded TransformData")
		}
	}
	input := newCurrentTransformInterpolator()
	if err := setCurrentTransformData(input, data); err != nil {
		return err
	}
	input.value.Data = c.clock.Data
	input.loaded = true
	if err := setCurrentControllerInput(c, input); err != nil {
		return err
	}
	return collapseCurrentPhysicalTransform(input)
}

func collapseCurrentPhysicalTransform(input *currentTransformInterpolator) error {
	if input == nil || input.life.terminal || input.life.snapshot || input.sampled != nil {
		return unsupportedCurrent("physical Transform Collapse requires its pre-admission input")
	}
	data := input.data
	if data == nil {
		return nil
	}

	view := currentLegacyTransformInput{pose: input.value.Pose, data: &data.value}
	view.collapse()
	var removed uint8
	if len(data.value.Rotation.Keys) == 0 && data.value.Rotation.Mode != 4 {
		removed |= 1
	}
	if len(data.value.Translation.Keys) == 0 {
		removed |= 2
	}
	if len(data.value.Scale.Keys) == 0 {
		removed |= 4
	}
	data.freed |= data.present & removed
	data.present &^= removed
	if view.data == nil {

		if err := setCurrentTransformData(input, nil); err != nil {
			return err
		}
	}
	input.value.Pose = view.pose
	return nil
}

func snapshotCurrentPhysicalTransformData(source *currentTransformDataSource, data *currentTransformData) *currentTransformDataSource {

	if source == nil || source.physical == nil {
		return source
	}
	view := *source
	view.physical = data
	if source.rotation != nil {
		v := *source.rotation
		v.keys = &data.value.Rotation
		view.rotation = &v
	}
	if source.translation != nil {
		v := *source.translation
		v.keys = &data.value.Translation
		v.derived = append([]currentPoint3Cubic(nil), v.derived...)
		v.tcb = append([]currentPoint3TCB(nil), v.tcb...)
		view.translation = &v
	}
	if source.scale != nil {
		v := *source.scale
		v.keys = &data.value.Scale
		v.derived = append([]currentFloatTCB(nil), v.derived...)
		view.scale = &v
	}
	view.xyz = snapshotCurrentPhysicalXYZSource(source.xyz, data)
	return &view
}

func snapshotCurrentPhysicalXYZSource(source *currentXYZSource, data *currentTransformData) *currentXYZSource {
	if source == nil {
		return nil
	}
	view := *source
	for axis, scalar := range source.axes {
		if scalar != nil {
			x := *scalar
			x.keys = &data.value.Euler[axis]
			x.derived = append([]currentFloatTCB(nil), x.derived...)
			view.axes[axis] = &x
		}
	}
	return &view
}
