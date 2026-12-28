// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type currentXYZSource struct {
	axes   [3]*currentFloatSource
	issues [3]error
}

type currentXYZKey struct {
	source  *currentXYZSource
	cursors [3]int
}

func prepareCurrentXYZ(record int32, axes *[3]KFTrack) *currentXYZSource {
	source := new(currentXYZSource)
	for axis := range source.axes {
		if len(axes[axis].Keys) != 0 {
			source.axes[axis], source.issues[axis] = prepareCurrentFloat(record, 0, &axes[axis])
		}
	}
	return source
}

func (s *currentXYZKey) sample(at float32) ([4]float32, error) {
	if s == nil || s.source == nil {
		return [4]float32{}, errors.New("CURRENT Transform lacks its physical shared XYZ key-block")
	}
	var angles [3]float32
	for axis, source := range s.source.axes {
		if err := s.source.issues[axis]; err != nil {
			return [4]float32{}, fmt.Errorf("CURRENT Transform XYZ axis %d: %w", axis, err)
		}
		if source == nil {
			continue
		}
		var err error
		angles[axis], err = source.sampleKeys(at, &s.cursors[axis])
		if err != nil {
			return [4]float32{}, fmt.Errorf("CURRENT Transform XYZ axis %d: %w", axis, err)
		}
	}
	return currentXYZQuaternion(angles)
}

func currentXYZQuaternion(angles [3]float32) ([4]float32, error) {
	var sine, cosine [3]float64
	for axis, angle := range angles {
		half := float32(pc24.Mul(float64(angle), .5))
		if !finite32(half) || math.Abs(float64(half)) >= 0x1p63 {
			return [4]float32{}, unsupportedCurrent("CURRENT Transform XYZ axis %d requires its out-of-range FSINCOS contract", axis)
		}
		s, c := pc24.SinCos(float64(half))
		if !finite32(s) || !finite32(c) {
			return [4]float32{}, unsupportedCurrent("CURRENT Transform XYZ requires qualified PC24 FSINCOS")
		}
		sine[axis], cosine[axis] = float64(s), float64(c)
	}
	sx, sy, sz := sine[0], sine[1], sine[2]
	cx, cy, cz := cosine[0], cosine[1], cosine[2]
	zsYs, zcYc := pc24.Mul(sz, sy), pc24.Mul(cz, cy)
	zsYc, zcYs := pc24.Mul(sz, cy), pc24.Mul(cz, sy)
	return [4]float32{
		float32(pc24.Add(pc24.Mul(cx, zcYc), pc24.Mul(zsYs, sx))),
		float32(pc24.Sub(pc24.Mul(zcYc, sx), pc24.Mul(zsYs, cx))),
		float32(pc24.Add(pc24.Mul(cx, zcYs), pc24.Mul(zsYc, sx))),
		float32(pc24.Sub(pc24.Mul(zsYc, cx), pc24.Mul(zcYs, sx))),
	}, nil
}

type currentXYZBank map[*KFCurve]*currentXYZKey

func (bank *currentXYZBank) link(source *currentTransformSource) *currentXYZKey {
	if source == nil || source.xyz == nil {
		return nil
	}
	if *bank == nil {
		*bank = make(currentXYZBank)
	}
	if block := (*bank)[source.data]; block != nil {
		return block
	}
	block := &currentXYZKey{source: source.xyz}
	(*bank)[source.data] = block
	return block
}

func (bank *currentXYZBank) linkPhysical(source *currentTransformSource, data *currentTransformData) *currentXYZKey {
	if data == nil || source == nil || source.xyz == nil {
		return bank.link(source)
	}
	if *bank == nil {
		*bank = make(currentXYZBank)
	}
	if data.xyz != nil {
		(*bank)[source.data] = data.xyz
	}
	data.xyz = bank.link(source)
	source.xyz = data.xyz.source
	return data.xyz
}

func (bank currentXYZBank) clone(memo currentXYZSnapshot) currentXYZBank {
	if bank == nil {
		return nil
	}
	out := make(currentXYZBank, len(bank))
	for data, block := range bank {
		out[data] = memo.clone(block)
	}
	return out
}

type currentXYZSnapshot map[*currentXYZKey]*currentXYZKey

func (memo currentXYZSnapshot) clone(source *currentXYZKey) *currentXYZKey {
	if source == nil {
		return nil
	}
	if copied := memo[source]; copied != nil {
		return copied
	}
	copy := *source
	memo[source] = &copy
	return &copy
}

func (p *InlinePlayback) shareCurrentXYZSnapshot(source *InlinePlayback, memo currentXYZSnapshot) error {
	if source == nil {
		return nil
	}
	for record, original := range source.transforms {
		if original.xyz == nil {
			continue
		}
		if p == nil || p == source {
			return errors.New("CURRENT snapshot factory lacks isolated XYZ input storage")
		}
		target := p.transforms[record]
		if target == nil || target == original || target.xyz == nil || target.xyz == original.xyz {
			return fmt.Errorf("CURRENT snapshot factory lacks XYZ input #%d copy", record)
		}

		if target.xyz.cursors != original.xyz.cursors ||
			target.xyz.source != original.xyz.source && memo[original.xyz] != target.xyz {
			return fmt.Errorf("CURRENT snapshot factory changed XYZ input #%d reached Data", record)
		}
		if copied := memo[original.xyz]; copied != nil {
			target.xyz = copied
		} else {
			memo[original.xyz] = target.xyz
		}
	}
	return nil
}
