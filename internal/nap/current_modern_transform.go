// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentTransformDataSource struct {
	record   int32
	kf       *KFRecord
	nif      *NIFRecordRange
	source   *KFCurve
	loaded   KFCurve
	physical *currentTransformData

	translation                                 *currentPoint3Source
	rotation                                    *currentQuaternionSource
	xyz                                         *currentXYZSource
	scale                                       *currentFloatSource
	translationIssue, rotationIssue, scaleIssue error
}

func (d *currentTransformData) sequenceProjection() *currentTransformDataSource {
	if d.prepared == nil {
		raw := d.value
		d.prepared = prepareCurrentTransformData(int32(d.record), &raw)
	}
	return d.prepared
}

func prepareCurrentTransformData(record int32, raw *KFCurve) *currentTransformDataSource {
	out := &currentTransformDataSource{record: record, source: raw, loaded: *raw}
	if raw.Rotation.Mode == 4 {
		out.xyz = prepareCurrentXYZ(record, &out.loaded.Euler)
	} else if len(raw.Rotation.Keys) > 0 {
		if raw.Rotation.Mode != 1 && raw.Rotation.Mode != 2 && raw.Rotation.Mode != 3 && raw.Rotation.Mode != 5 {
			out.rotationIssue = unsupportedCurrent("CURRENT Quaternion requires key type %d Load/FillDerived operator", raw.Rotation.Mode)
		} else {
			var loaded KFTrack
			loaded, out.rotationIssue = loadCurrentQuaternionKeys(raw.Rotation)

			out.loaded.Rotation = loaded
			if out.rotationIssue == nil {
				if loaded.Mode == 2 || loaded.Mode == 3 {
					out.rotation = &currentQuaternionSource{keys: &out.loaded.Rotation}
				} else {
					out.rotation, out.rotationIssue = prepareCurrentQuaternion(&out.loaded.Rotation)
				}
			}
		}
	}
	if len(raw.Translation.Keys) > 0 {
		out.translation, out.translationIssue = prepareCurrentPoint3(record,
			[3]float32{currentBlendUnset, currentBlendUnset, currentBlendUnset}, &out.loaded.Translation)
	}
	if len(raw.Scale.Keys) > 0 {
		out.scale, out.scaleIssue = prepareCurrentFloat(record, currentBlendUnset, &out.loaded.Scale)
	}
	return out
}

func prepareCurrentModernTransform(record int32, input *KFInterpolator, data *currentTransformDataSource) (*currentTransformSource, error) {
	if input == nil {
		return nil, errors.New("CURRENT Transform lacks its serialized input fields")
	}
	if why := transformValidityIssue(&input.Pose); why != "" {
		return nil, unsupportedCurrent("CURRENT Transform: %s", why)
	}
	for _, value := range currentTransformPoseValues(input.Pose) {
		if !finite32(value) {
			return nil, unsupportedCurrent("CURRENT Transform requires its nonfinite posed input contract")
		}
	}
	source := &currentTransformSource{record: record, pose: input.Pose, loadedData: data}
	if data != nil {
		source.data = &data.loaded
		if data.physical != nil {
			source.data = &data.physical.value
		}
		source.xyz = data.xyz
		source.translation, source.translationIssue = data.translation, data.translationIssue
		source.rotation, source.rotationIssue = data.rotation, data.rotationIssue
		source.scale, source.scaleIssue = data.scale, data.scaleIssue
	}
	return source, nil
}

func bindCurrentModernTransform(records []NIFRecordRange, owner, id int32, version uint32, data map[int32]*currentTransformDataSource) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("CURRENT Transform owner/controller outside source")
	}
	record := &records[id]
	control := record.Clock
	if record.Type != "NiTransformController" || control == nil || control.Target != owner ||
		control.Interpolator < 0 || int(control.Interpolator) >= len(records) || records[owner].Local == nil {
		return ch, errors.New("CURRENT Transform lacks its physical owner/clock/input")
	}
	if record.Animation != nil {
		version = record.Animation.Version
	}
	if !finite32(control.Frequency) || !finite32(control.Phase) || !finite32(control.Start) || !finite32(control.Stop) {
		return ch, errors.New("nonfinite CURRENT Transform clock")
	}
	flags, err := currentControllerLoadFlags(version, control.Flags, 0x80, control.Backwards)
	if err != nil {
		return ch, err
	}
	ch.clock = *control
	ch.clock.Flags, err = currentInterpControllerLoadFlags(version, flags.flags, control.ManagerControlledByte)
	if err != nil {
		return ch, err
	}
	if ch.clock.Flags&0x20 != 0 {
		return ch, unsupportedCurrent("CURRENT Transform controller requires its managed input producer")
	}
	inputRecord := &records[control.Interpolator]
	input := inputRecord.TransformInterpolator
	if inputRecord.Type != "NiTransformInterpolator" || input == nil {
		return ch, errors.New("CURRENT Transform lacks its serialized interpolator")
	}
	if input.Data < -1 {
		return ch, errors.New("CURRENT Transform has an invalid negative Data reference")
	}
	var loaded *currentTransformDataSource
	if input.Data >= 0 {
		if int(input.Data) >= len(records) {
			return ch, errors.New("CURRENT Transform Data outside source")
		}
		raw := &records[input.Data]
		if (raw.Type != "NiTransformData" && raw.Type != "NiKeyframeData") || raw.TransformData == nil {
			return ch, errors.New("CURRENT Transform Data has no physical typed layout")
		}
		loaded = data[input.Data]
		if loaded == nil {
			loaded = prepareCurrentTransformData(input.Data, raw.TransformData)
			loaded.nif, loaded.kf = raw, raw.Animation
			data[input.Data] = loaded
		}
	}
	ch.transformInput, err = prepareCurrentModernTransform(control.Interpolator, input, loaded)
	return ch, err
}

type currentTransformDataIdentity struct {
	file   *KFFile
	record int32
}
type currentTransformDataBank map[currentTransformDataIdentity]*currentTransformDataSource

func currentOrdinaryTransformRecord(track *trackBinding) *KFRecord {
	if track == nil {
		return nil
	}
	id := track.sourceInput
	if id.constructed || id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return nil
	}
	record := &id.file.Records[id.record]
	if record.Type != "NiTransformInterpolator" {
		return nil
	}
	return record
}

func (a *CurrentActor) bindInputTransform(track *trackBinding) error {
	record := currentOrdinaryTransformRecord(track)
	if record == nil {
		return nil
	}
	id := track.sourceInput
	if a.transforms[id] != nil {
		return nil
	}
	input := record.Interpolator
	if input == nil {
		return errors.New("managed CURRENT Transform lacks its serialized input fields")
	}
	if input.Data < -1 {
		return errors.New("managed CURRENT Transform has an invalid negative Data reference")
	}
	var loaded *currentTransformDataSource
	if input.Data >= 0 {
		if int(input.Data) >= len(id.file.Records) {
			return errors.New("managed CURRENT Transform Data outside source")
		}
		raw := &id.file.Records[input.Data]
		if (raw.Type != "NiTransformData" && raw.Type != "NiKeyframeData") || raw.Transform == nil {
			return errors.New("managed CURRENT Transform Data has no physical typed layout")
		}
		key := currentTransformDataIdentity{file: id.file, record: input.Data}
		if a.transformData == nil {
			a.transformData = make(currentTransformDataBank)
		}
		loaded = a.transformData[key]
		if loaded == nil {
			loaded = prepareCurrentTransformData(input.Data, raw.Transform)
			loaded.kf = raw
			a.transformData[key] = loaded
		}
	}
	source, err := prepareCurrentModernTransform(id.record, input, loaded)
	if err != nil {
		return fmt.Errorf("managed CURRENT Transform #%d: %w", id.record, err)
	}
	if a.transforms == nil {
		a.transforms = make(currentKFTransforms)
	}
	a.transforms[id] = &currentTransformState{source: source, value: source.pose, last: currentBlendUnset, xyz: a.transformXYZ.link(source)}
	return nil
}

func (b currentTransformDataBank) clone() currentTransformDataBank {
	if b == nil {
		return nil
	}
	out := make(currentTransformDataBank, len(b))
	for id, data := range b {
		out[id] = data
	}
	return out
}
