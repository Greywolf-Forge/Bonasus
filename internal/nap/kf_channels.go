// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type scalarTrack struct {
	source *KFInterpolator
	posed  *float32
	keys   *KFTrack
	spline *splineChannel
}

func bindScalar(it *KFInterpolator, file *KFFile) (*scalarTrack, error) {
	return bindScalarInputs(it, file, false)
}

func bindScalarInputs(it *KFInterpolator, file *KFFile, currentInputs bool) (*scalarTrack, error) {
	b := &scalarTrack{source: it}
	if currentInputs && it.Spline != nil {
		return b, nil
	}
	if it.Spline != nil {
		var err error
		b.spline, err = it.Spline.prepare(file.Records, 1)
		if err != nil {
			return nil, err
		}
	} else if it.Data >= 0 {
		if int(it.Data) >= len(file.Records) || file.Records[it.Data].Type != "NiFloatData" || file.Records[it.Data].Track == nil {
			return nil, errors.New("missing KF scalar keys")
		}
		keys := tcbChannel(*file.Records[it.Data].Track)
		if err := validateTrack(keys); err != nil {
			return nil, err
		}
		if len(keys.Keys) != 0 {
			b.keys = &keys
		}
	}
	return b, nil
}

func (b *scalarTrack) at(t float32) (float32, error) {

	v := float32(-math.MaxFloat32)
	if b.source != nil {
		v = b.source.Scalar
	}
	if b.posed != nil {
		v = *b.posed
	}
	if b.spline != nil {
		v = b.spline.at(t)[0]
	} else if b.keys != nil {
		v = channel(*b.keys, t, 0)
	}
	if !finite32(v) {
		return 0, errors.New("nonfinite KF scalar")
	}
	return v, nil
}

func (b *scalarTrack) sample(t float32) (float32, bool, error) {
	v, err := b.at(t)
	return v, err == nil && math.Float32bits(v) != 0xff7fffff, err
}

func bindBool(it *KFInterpolator, f *KFFile) (*bool, *KFTrack, error) {
	if it == nil || !sourceBoolByte(it.Scalar) || it.Data < -1 {
		return nil, nil, errors.New("invalid KF Bool value/data reference")
	}
	if it.Data >= 0 {
		if int(it.Data) >= len(f.Records) || f.Records[it.Data].Type != "NiBoolData" {
			return nil, nil, errors.New("missing bool key data")
		}
		keys := f.Records[it.Data].Track
		if err := validateCurrentBoolKeys(keys); err != nil {
			return nil, nil, err
		}
		if len(keys.Keys) != 0 {
			return nil, keys, nil
		}
	}
	if it.Scalar == 2 {
		return nil, nil, nil
	}
	inactive := it.Scalar == 0
	return &inactive, nil, nil
}
