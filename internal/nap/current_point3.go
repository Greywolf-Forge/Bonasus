// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type currentPoint3Source struct {
	record      int32
	value       [3]float32
	keys        *KFTrack
	derived     []currentPoint3Cubic
	tcb         []currentPoint3TCB
	compactPose bool
	compact     *KFCompactChannel
}
type currentPoint3Cubic struct{ quadratic, cubic [3]float32 }
type currentPoint3State struct {
	compact *currentCompactInput
	source  *currentPoint3Source
	value   [3]float32
	key     int
	last    float32
}

func deriveCurrentPoint3Cubic(left, right *KFKey) currentPoint3Cubic {
	a, b, o, in := left.Value, right.Value, left.Out, right.In
	dx := pc24.Sub(float64(b[0]), float64(a[0]))
	dy := pc24.Sub(float64(b[1]), float64(a[1]))
	dz := float64(float32(pc24.Sub(float64(b[2]), float64(a[2]))))
	ax := float64(float32(pc24.Add(pc24.Add(float64(o[0]), float64(o[0])), float64(in[0]))))
	ay := pc24.Add(pc24.Add(float64(o[1]), float64(o[1])), float64(in[1]))
	az := pc24.Add(float64(float32(pc24.Add(float64(o[2]), float64(o[2])))), float64(in[2]))
	return currentPoint3Cubic{
		quadratic: [3]float32{
			float32(pc24.Sub(float64(float32(pc24.Mul(dx, 3))), ax)),
			float32(pc24.Sub(pc24.Mul(dy, 3), ay)),
			float32(pc24.Sub(float64(float32(pc24.Mul(dz, 3))), az)),
		},
		cubic: [3]float32{
			float32(pc24.Sub(pc24.Add(float64(in[0]), float64(o[0])), float64(float32(pc24.Add(dx, dx))))),
			float32(pc24.Sub(pc24.Add(float64(o[1]), float64(in[1])), pc24.Add(dy, dy))),
			float32(pc24.Sub(float64(float32(pc24.Add(float64(o[2]), float64(in[2])))), pc24.Add(dz, dz))),
		},
	}
}

func sampleCurrentPoint3Cubic(key *KFKey, coefficients currentPoint3Cubic, fraction float32) [3]float32 {
	t := float64(fraction)
	q, c := coefficients.quadratic, coefficients.cubic
	xq := float64(float32(pc24.Add(pc24.Mul(t, float64(c[0])), float64(q[0]))))
	xm := float64(float32(pc24.Mul(xq, t)))
	yq := pc24.Add(pc24.Mul(t, float64(c[1])), float64(q[1]))
	ym := float64(float32(pc24.Mul(yq, t)))
	yl := float64(float32(pc24.Add(ym, float64(key.Out[1]))))
	zc := float64(float32(pc24.Mul(t, float64(c[2]))))
	zq := pc24.Add(zc, float64(q[2]))
	zl := float64(float32(pc24.Add(pc24.Mul(zq, t), float64(key.Out[2]))))
	zp := float64(float32(pc24.Mul(zl, t)))
	return [3]float32{
		float32(pc24.Add(pc24.Mul(pc24.Add(xm, float64(key.Out[0])), t), float64(key.Value[0]))),
		float32(pc24.Add(pc24.Mul(yl, t), float64(key.Value[1]))),
		float32(pc24.Add(zp, float64(key.Value[2]))),
	}
}

func sampleCurrentPoint3Linear(left, right *KFKey, fraction float32) [3]float32 {
	t := float64(fraction)
	inv := pc24.Sub(1, t)
	ax := pc24.Mul(inv, float64(left.Value[0]))
	ay := float64(float32(pc24.Mul(inv, float64(left.Value[1]))))
	az := float64(float32(pc24.Mul(inv, float64(left.Value[2]))))
	bx := pc24.Mul(t, float64(right.Value[0]))
	by := float64(float32(pc24.Mul(t, float64(right.Value[1]))))
	bz := float64(float32(pc24.Mul(t, float64(right.Value[2]))))
	return [3]float32{float32(pc24.Add(bx, ax)), float32(pc24.Add(by, ay)), float32(pc24.Add(bz, az))}
}

func bindCurrentPoint3(records []NIFRecordRange, id int32) (*currentPoint3Source, error) {
	if id < 0 || int(id) >= len(records) {
		return nil, errors.New("invalid CURRENT Point3 record")
	}
	input := &records[id]
	if input.Type != "NiPoint3Interpolator" || input.PointInterpolator == nil {
		return nil, unsupportedCurrent("CURRENT Point3 requires its %s input operator", input.Type)
	}
	raw := input.PointInterpolator
	if raw.Data < -1 || int(raw.Data) >= len(records) {
		return nil, errors.New("invalid CURRENT Point3 Data reference")
	}
	var keys *KFTrack
	if raw.Data >= 0 {
		data := &records[raw.Data]
		if data.Type != "NiPosData" || data.Position == nil {
			return nil, errors.New("CURRENT Point3 lacks physical PosData")
		}
		keys = data.Position
	}
	return prepareCurrentPoint3(id, raw.Point, keys)
}

func prepareCurrentPoint3(record int32, value [3]float32, keys *KFTrack) (*currentPoint3Source, error) {
	out := &currentPoint3Source{record: record, value: value, keys: keys}
	for _, v := range out.value {
		if !finite32(v) {
			return nil, errors.New("nonfinite CURRENT Point3 posed input")
		}
	}
	if keys != nil {
		if err := validateTrackKeys(*out.keys); err != nil {
			return nil, err
		}
		if len(out.keys.Keys) > 1 && out.keys.Mode != 1 && out.keys.Mode != 2 && out.keys.Mode != 3 {
			return nil, unsupportedCurrent("CURRENT Point3 requires key type %d operator", out.keys.Mode)
		}
		if err := validateTrackMode(*out.keys); err != nil {
			return nil, err
		}
		if len(out.keys.Keys) > 1 && out.keys.Mode == 3 {
			var err error
			out.tcb, err = prepareCurrentPoint3TCB(out.keys.Keys)
			if err != nil {
				return nil, err
			}
		}
		if len(out.keys.Keys) > 1 && (out.keys.Mode == 2 || out.keys.Mode == 3) {
			out.derived = make([]currentPoint3Cubic, len(out.keys.Keys)-1)
			for i := range out.derived {
				left, right := out.keys.Keys[i], out.keys.Keys[i+1]
				if out.keys.Mode == 3 {
					copy(left.Out[:3], out.tcb[i].outgoing[:])
					copy(right.In[:3], out.tcb[i+1].incoming[:])
				}

				out.derived[i] = deriveCurrentPoint3Cubic(&left, &right)
				for _, component := range [2][3]float32{out.derived[i].quadratic, out.derived[i].cubic} {
					for _, v := range component {
						if !finite32(v) {
							return nil, errors.New("nonfinite derived CURRENT Point3 coefficient")
						}
					}
				}
			}
		}
	}
	return out, nil
}

func (source *currentPoint3Source) sampleKeys(at float32, cursor *int) ([3]float32, error) {
	keys := source.keys.Keys
	if len(keys) == 1 {
		return [3]float32{keys[0].Value[0], keys[0].Value[1], keys[0].Value[2]}, nil
	}
	if len(keys) < 2 || *cursor < 0 || *cursor >= len(keys) {
		return [3]float32{}, errors.New("invalid CURRENT Point3 cursor")
	}
	if v, ok := source.keys.tailValue(at); ok {
		return [3]float32{v[0], v[1], v[2]}, nil
	}
	if at < keys[*cursor].Time {
		*cursor = 0
	}
	for *cursor+1 < len(keys) && at > keys[*cursor+1].Time {
		(*cursor)++
	}
	if *cursor+1 >= len(keys) {
		if source.keys.Mode == 2 || source.keys.Mode == 3 {

			return [3]float32{}, unsupportedCurrent("CURRENT Point3 has no prepared cubic segment for its last key")
		}
		return [3]float32{}, errors.New("CURRENT Point3 cursor has no following key")
	}
	left, right := &keys[*cursor], &keys[*cursor+1]
	fraction := float32(pc24.Div(pc24.Sub(float64(at), float64(left.Time)), pc24.Sub(float64(right.Time), float64(left.Time))))
	switch source.keys.Mode {
	case 1:
		return sampleCurrentPoint3Linear(left, right, fraction), nil
	case 2:
		return sampleCurrentPoint3Cubic(left, source.derived[*cursor], fraction), nil
	case 3:

		key := *left
		copy(key.Out[:3], source.tcb[*cursor].outgoing[:])
		return sampleCurrentPoint3Cubic(&key, source.derived[*cursor], fraction), nil
	default:
		return [3]float32{}, unsupportedCurrent("CURRENT Point3 requires key type %d operator", source.keys.Mode)
	}
}

func (s *currentPoint3State) sample(at float32) ([3]float32, bool, error) {
	if s == nil || s.source == nil {
		return [3]float32{}, false, errors.New("invalid physical CURRENT Point3/time")
	}
	if s.source.compact != nil {
		return s.sampleCompact(at)
	}
	if !finite32(at) {
		return [3]float32{}, false, errors.New("invalid physical CURRENT Point3/time")
	}
	if at != s.last && s.source.keys != nil && len(s.source.keys.Keys) > 0 {
		value, err := s.source.sampleKeys(at, &s.key)
		if err != nil {
			return s.value, false, err
		}
		s.value = value
	}
	for _, v := range s.value {
		if !finite32(v) {
			return s.value, false, errors.New("nonfinite retained CURRENT Point3 sample")
		}
	}
	if s.value == ([3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}) {
		return s.value, false, nil
	}
	if at != s.last {
		s.last = at
	}
	return s.value, true, nil
}

func (p *InlinePlayback) addCurrentPoint3(source *currentPoint3Source) {
	if source == nil {
		return
	}
	if p.points == nil {
		p.points = make(map[int32]*currentPoint3State)
	}
	if p.points[source.record] == nil {
		p.points[source.record] = &currentPoint3State{source: source, value: source.value, last: -math.MaxFloat32}
	}
}
func (p *InlinePlayback) prepareCurrentPoints() {
	p.points = make(map[int32]*currentPoint3State)
	for _, ch := range p.source.channels {
		p.addCurrentPoint3(ch.pointInput)
	}
}
func (p *InlinePlayback) sampleCurrentPoint3(source *currentPoint3Source, at float32) ([3]float32, bool, error) {
	if source == nil {
		return [3]float32{}, false, nil
	}
	state := p.points[source.record]
	if state == nil {
		return [3]float32{}, false, fmt.Errorf("missing physical CURRENT Point3 #%d", source.record)
	}
	return state.sample(at)
}
func (p *InlinePlayback) cloneCurrentPoints(source *InlinePlayback) {
	p.points = make(map[int32]*currentPoint3State, len(source.points))
	for id, state := range source.points {
		copy := *state
		copy.compact = state.compact.snapshot(nil)
		p.points[id] = &copy
	}
}
