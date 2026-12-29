// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func bindInlinePath(records []NIFRecordRange, id int32) (_ *currentTransformInterpolator, err error) {
	record := &records[id]
	if record.Animation == nil || record.Animation.Path == nil {
		return nil, fmt.Errorf("inline Path #%d lacks its descriptor", id)
	}
	wire := record.Animation.Path
	input := newCurrentPathInterpolator()
	defer func() { err = errors.Join(err, input.destroyPath()) }()
	input.record, input.loaded = int(id), true
	v := input.path
	v.flags, v.bankDirection = wire.Flags, wire.BankDirection
	v.maxBankAngle, v.smoothing, v.followAxis = wire.MaxBankAngle, wire.Smoothing, wire.FollowAxis
	v.pathRef, v.percentRef, v.refsRead = wire.Path, wire.Percent, 3
	err = input.linkPathData(func(ref int32) (CurrentKeyDataReference, error) {
		if ref == -1 {
			return CurrentKeyDataReference{}, nil
		}
		if ref < 0 || int(ref) >= len(records) {
			return CurrentKeyDataReference{}, fmt.Errorf("inline Path #%d has invalid key reference %d", id, ref)
		}
		src := &records[ref]
		if ref == wire.Path && src.Type != "NiPosData" || ref == wire.Percent && src.Type != "NiFloatData" {
			return CurrentKeyDataReference{}, fmt.Errorf("inline Path #%d has unexpected %s keys", id, src.Type)
		}
		keys, err := newCurrentKeyData(src.Type)
		if err != nil {
			return CurrentKeyDataReference{}, err
		}
		keys.record = int(ref)
		r := kfReader{kfmReader: kfmReader{nifPayload: nifPayload{data: src.Raw}}, recordCount: uint32(len(records)), version: record.Animation.Version}
		if _, err := loadCurrentKeyData(&r, keys); err != nil {
			return CurrentKeyDataReference{}, err
		}
		if r.remaining() != 0 {
			return CurrentKeyDataReference{}, fmt.Errorf("inline Path #%d left unread bytes in %s #%d", id, src.Type, ref)
		}
		return CurrentKeyDataReference{keys}, nil
	})
	if err != nil {
		return nil, err
	}
	return newCurrentAnimationSnapshot().input(input), nil
}

func (p *InlinePlayback) sampleInlinePath(c *inlineChannel, at float32) error {
	input := p.paths[c.clock.Interpolator]
	output := currentLegacyUnsetTransform()
	valid, err := input.samplePhysicalPath(at, func() NIFMatrix3Raw {
		return NIFMatrix3Raw(ProcessEffects().ConstructionProfile().TextureMatrix)
	}, &output, p.pathBank)
	if !valid || err != nil {
		return err
	}
	return p.publishInlineTransform(c, output)
}
