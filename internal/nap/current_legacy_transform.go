// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentLegacyTransformInput struct {
	pose KFTransform
	data *KFCurve
}
type currentLegacyTransformLink struct {
	data       map[int32]*KFCurve
	inputs     map[int32]*currentLegacyTransformInput
	xyz        map[*KFCurve]*currentXYZSource
	quaternion map[*KFCurve]*currentQuaternionSource
}

func currentLegacyUnsetTransform() KFTransform {
	const u = currentBlendUnset
	return KFTransform{Translation: [3]float32{u, u, u}, Rotation: [4]float32{u, u, u, u}, Scale: u}
}

func (input *currentLegacyTransformInput) collapse() {
	data := input.data
	if data == nil {
		return
	}
	pose := currentLegacyUnsetTransform()
	if len(data.Translation.Keys) == 0 {
		data.Translation = KFTrack{}
		if input.pose.Translation[0] != currentBlendUnset {
			pose.Translation = input.pose.Translation
		}
	} else if legacyConstantKeys(data.Translation, 3) {
		copy(pose.Translation[:], data.Translation.Keys[0].Value[:3])
		data.Translation = KFTrack{}
	} else if input.pose.Translation[0] != currentBlendUnset {
		pose.Translation = input.pose.Translation
	}

	if data.Rotation.Mode != 4 && len(data.Rotation.Keys) == 0 {
		data.Rotation = KFTrack{}
		if input.pose.Rotation[1] != currentBlendUnset {
			pose.Rotation = input.pose.Rotation
		}
	} else if data.Rotation.Mode != 4 && legacyConstantKeys(data.Rotation, 4) {
		pose.Rotation = data.Rotation.Keys[0].Value
		data.Rotation = KFTrack{}
	} else if input.pose.Rotation[1] != currentBlendUnset {
		pose.Rotation = input.pose.Rotation
	}
	if len(data.Scale.Keys) == 0 {
		data.Scale = KFTrack{}
		if input.pose.Scale != currentBlendUnset {
			pose.Scale = input.pose.Scale
		}
	} else if legacyConstantKeys(data.Scale, 1) {
		pose.Scale = data.Scale.Keys[0].Value[0]
		data.Scale = KFTrack{}
	} else if input.pose.Scale != currentBlendUnset {
		pose.Scale = input.pose.Scale
	}
	if len(data.Translation.Keys) == 0 && len(data.Rotation.Keys) == 0 && data.Rotation.Mode != 4 && len(data.Scale.Keys) == 0 {
		input.data = nil
	}
	input.pose = pose
}

func (f *KFFile) legacyTransformLink() (*currentLegacyTransformLink, error) {
	return legacyTransformLinkRecords(f.Records)
}

func legacyTransformLinkRecords(records []KFRecord) (*currentLegacyTransformLink, error) {
	data := make(map[int32]*KFCurve)
	for index, record := range records {
		if record.Type != "NiKeyframeData" && record.Type != "NiTransformData" {
			continue
		}
		if record.Transform == nil {
			return nil, fmt.Errorf("legacy transform Data #%d has no typed channels", index)
		}
		copy := *record.Transform
		data[int32(index)] = &copy
	}

	for index, record := range records {
		known := func(id int32) bool {
			if record.Controller != nil && (record.Type == "NiKeyframeController" || record.Type == "NiTransformController") {
				return record.Controller.Data == id
			}
			return record.Type == "NiTransformInterpolator" && record.Interpolator != nil && record.Interpolator.Data == id
		}
		check := func(id int32) error {
			if _, exists := data[id]; exists && !known(id) {
				return unsupportedCurrent("legacy transform Data #%d has an unqualified physical Link consumer #%d %s", id, index, record.Type)
			}
			return nil
		}
		for _, ref := range record.References {
			if err := check(ref.Value); err != nil {
				return nil, err
			}
		}
		if record.Controller != nil {
			if err := check(record.Controller.Data); err != nil {
				return nil, err
			}
		}
		if record.Interpolator != nil {
			if err := check(record.Interpolator.Data); err != nil {
				return nil, err
			}
		}
	}
	inputs := make(map[int32]*currentLegacyTransformInput)
	for index, record := range records {
		if record.Type != "NiKeyframeController" && record.Type != "NiTransformController" {
			continue
		}
		controller := record.Controller
		if controller == nil || controller.Interpolator != -1 {
			return nil, unsupportedCurrent("legacy transform controller #%d lacks its direct Data Link layout", index)
		}
		input := &currentLegacyTransformInput{pose: currentLegacyUnsetTransform()}
		if controller.Data != -1 {
			input.data = data[controller.Data]
			if input.data == nil {
				return nil, fmt.Errorf("legacy transform controller #%d does not select transform Data #%d", index, controller.Data)
			}
		}
		input.collapse()
		inputs[int32(index)] = input
	}
	return &currentLegacyTransformLink{data: data, inputs: inputs}, nil
}

func currentLegacyTransformLoadLinkRecords(records []KFRecord) (*currentLegacyTransformLink, error) {
	loaded := append([]KFRecord(nil), records...)
	xyz := make(map[int32]*currentXYZSource)
	quaternion := make(map[int32]struct{})
	for index, record := range loaded {
		if (record.Type != "NiKeyframeData" && record.Type != "NiTransformData") || record.Transform == nil {
			continue
		}
		rotation := record.Transform.Rotation
		if rotation.Mode == 4 {

			xyz[int32(index)] = prepareCurrentXYZ(int32(index), &record.Transform.Euler)
			continue
		}
		if len(rotation.Keys) == 0 || (rotation.Mode != 1 && rotation.Mode != 2 && rotation.Mode != 3 && rotation.Mode != 5) {
			continue
		}
		keys, err := loadCurrentQuaternionKeys(rotation)
		if err != nil {
			return nil, fmt.Errorf("CURRENT TransformData #%d Quaternion Load: %w", index, err)
		}
		data := *record.Transform
		data.Rotation = keys
		loaded[index].Transform = &data
		if rotation.Mode == 2 || rotation.Mode == 3 {
			quaternion[int32(index)] = struct{}{}
		}
	}
	linked, err := legacyTransformLinkRecords(loaded)
	if err != nil {
		return nil, err
	}
	linked.xyz = make(map[*KFCurve]*currentXYZSource, len(xyz))
	for record, source := range xyz {
		linked.xyz[linked.data[record]] = source
	}

	linked.quaternion = make(map[*KFCurve]*currentQuaternionSource, len(quaternion))
	for record := range quaternion {
		data := linked.data[record]
		if len(data.Rotation.Keys) != 0 {
			linked.quaternion[data] = &currentQuaternionSource{keys: &data.Rotation}
		}
	}
	return linked, nil
}
