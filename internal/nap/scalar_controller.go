package nap

import (
	"errors"
	"math"
)

type ScalarController struct {
	Clock   KFController
	Keys    KFTrack
	Default float32
}

func materialOpacity(owner int32, records []NIFRecordRange) (*ScalarController, error) {
	if owner < 0 {
		return nil, nil
	}
	var result *ScalarController
	for _, ref := range records[owner].References {
		if ref.Role != "controller" || ref.Value < 0 {
			continue
		}
		seen := make(map[int32]bool)
		for i := ref.Value; i >= 0; {
			if seen[i] {
				return nil, errors.New("cyclic material controller chain")
			}
			seen[i] = true
			r := &records[i]
			if r.Type != "NiAlphaController" || r.Clock == nil || r.Clock.Target != owner || result != nil {
				return nil, errors.New("unsupported material controller")
			}
			c := r.Clock
			if c.Interpolator < 0 {
				return nil, errors.New("material alpha interpolator missing")
			}
			it := records[c.Interpolator].FloatInterpolator
			if it == nil {
				return nil, errors.New("material alpha interpolator type")
			}
			result = &ScalarController{Clock: *c, Default: it.Scalar}
			if it.Data >= 0 {
				k := records[it.Data].FloatData
				if k == nil {
					return nil, errors.New("material alpha keys missing")
				}
				result.Keys = tcbChannel(*k)
				if e := validateTrack(result.Keys); e != nil {
					return nil, e
				}
			}
			if len(result.Keys.Keys) > 1 && (!finite32(c.Start) || !finite32(c.Stop) || !finite32(c.Frequency) || !finite32(c.Phase) || c.Stop <= c.Start || c.Flags>>1&3 == 3) {
				return nil, errors.New("invalid material alpha interval")
			}
			i = c.Next
		}
	}
	return result, nil
}
func (s *ScalarController) At(seconds float64, fallback float32) float32 {
	if s == nil || s.Clock.Flags&8 == 0 {
		return fallback
	}
	if len(s.Keys.Keys) == 0 {
		return s.Default
	}
	if len(s.Keys.Keys) == 1 {
		return s.Keys.Keys[0].Value[0]
	}
	c := s.Clock
	t := seconds*float64(c.Frequency) + float64(c.Phase)
	start, stop := float64(c.Start), float64(c.Stop)
	span := stop - start
	switch c.Flags >> 1 & 3 {
	case 0:
		t = start + positiveMod(t-start, span)
	case 1:
		t = stop - math.Abs(positiveMod(t-start, 2*span)-span)
	case 2:
		t = max(start, min(stop, t))
	}
	return channel(s.Keys, float32(t), 0)
}
func positiveMod(x, span float64) float64 {
	r := math.Mod(x, span)
	if r < 0 {
		r += span
	}
	return r
}
