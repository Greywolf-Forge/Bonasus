// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (t *KFTrack) permitSequenceTail(stop float32) bool {
	if len(t.Keys) < 2 || t.boundedRotation || t.sequenceTail != nil || !finite32(stop) || !(stop > t.Keys[len(t.Keys)-1].Time) {
		return false
	}
	for i, k := range t.Keys {
		if !finite32(k.Time) || i > 0 && !(k.Time > t.Keys[i-1].Time) {
			return false
		}
		for _, v := range k.Value {
			if !finite32(v) {
				return false
			}
		}
	}
	t.sequenceTail = &stop
	return true
}

func (t *KFTrack) boundRotation(start, stop float32) bool {
	n := len(t.Keys)
	if t.boundedRotation || t.sequenceTail != nil || n < 3 || (t.Mode != 1 && t.Mode != 5) ||
		!(start < stop) || !(t.Keys[0].Time <= start) || t.Keys[n-2].Time != stop || !(t.Keys[n-1].Time < stop) {
		return false
	}
	bound := *t
	bound.boundedRotation = true
	if validateCurrentQuaternionKeys(&bound) != nil {
		return false
	}
	t.boundedRotation = true
	return true
}

func (t *KFTrack) tailValue(at float32) ([4]float32, bool) {
	if t.sequenceTail != nil && len(t.Keys) >= 2 && at <= *t.sequenceTail {
		last := &t.Keys[len(t.Keys)-1]
		if at > last.Time {
			return last.Value, true
		}
	}
	return [4]float32{}, false
}

func (s *currentSourceStream) qualifySequenceTails(path string, walk NIFRecordWalk) {
	if s.assets == nil || s.assets.extendedNAP == nil || len(walk.Roots) == 0 {
		return
	}
	record := func(id int32) *KFRecord {
		if id < 0 || int(id) >= len(walk.Records) || int(id) >= len(s.records) {
			return nil
		}
		return walk.Records[id].Animation
	}
	root := record(walk.Roots[0].Value)
	if root == nil || root.Sequence == nil {
		return
	}
	seq := root.Sequence
	if !finite32(seq.Start) || !finite32(seq.Stop) || seq.Stop < seq.Start {
		return
	}
	var count int
	var first float32
	apply := func(t *KFTrack) {
		if !t.permitSequenceTail(seq.Stop) {
			return
		}
		last := t.Keys[len(t.Keys)-1].Time
		if count == 0 || last < first {
			first = last
		}
		count++
	}
	for _, block := range seq.Blocks {
		obj := record(block.Interpolator)
		if obj == nil || obj.Interpolator == nil {
			continue
		}
		id := obj.Interpolator.Data
		if id < 0 || int(id) >= len(s.records) {
			continue
		}
		source := &s.records[id]
		if d := source.transformData; d != nil {
			apply(&d.value.Translation)
			q := &d.value.Rotation
			if q.boundRotation(seq.Start, seq.Stop) {
				last := len(q.Keys) - 1
				s.assets.extendedNAP(fmt.Sprintf("Bonasus extension: %q rotation data #%d key %d out of order at %g, unreachable after sequence stop %g", path, id, last, q.Keys[last].Time, seq.Stop))
			} else {
				apply(q)
			}
			for i := range d.value.Euler {
				apply(&d.value.Euler[i])
			}
			apply(&d.value.Scale)
		}
		if d := source.keyData; d != nil && (source.kind == "NiFloatData" || source.kind == "NiPosData" || source.kind == "NiBoolData") {
			apply(&d.track)
		}
	}
	if count > 0 {
		s.assets.extendedNAP(fmt.Sprintf("Bonasus extension: %q has %d track(s) ending before sequence stop %g (earliest %g), enabled GenInterpDefault for their tails", path, count, seq.Stop, first))
	}
}

func (t *KFTrack) sampleBool(at float32, cursor *int) (byte, error) {
	if value, ok := t.tailValue(at); ok && cursor != nil && *cursor >= 0 && *cursor < len(t.Keys) {

		*cursor = len(t.Keys) - 2
		return byte(value[0]), nil
	}
	return sourceBoolKey(t.Keys, at, cursor)
}
