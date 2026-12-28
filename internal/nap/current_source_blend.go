// SPDX-License-Identifier: MIT
package nap

func isCurrentSourceBlendKind(kind string) bool {
	return kind == "NiBlendBoolInterpolator" || kind == "NiBlendFloatInterpolator"
}

func newCurrentSourceBlend(kind string) (*currentBlend, error) {
	if !isCurrentSourceBlendKind(kind) {
		return nil, unsupportedCurrent("SOURCE Blend factory lacks its typed %s receiver", kind)
	}
	b := newCurrentBlendBase(0, 0)
	b.slots = nil
	b.life = &currentAnimationLifetime{kind: kind}
	return b, nil
}

func (s *currentSourceStream) loadSourceBlend(r *kfReader, b *currentBlend) (*KFBlendInterpolator, error) {
	if s == nil || r == nil || s.version != 0x14000004 || r.version != 0x14000004 {
		return nil, unsupportedCurrent("SOURCE Blend requires exact20.0.0.4 Load ABI")
	}
	if b == nil || b.life == nil || b.life.terminal || b.life.snapshot || !isCurrentSourceBlendKind(b.life.kind) {
		return nil, unsupportedCurrent("SOURCE Blend Load lacks its live typed factory receiver")
	}
	wire := &KFBlendInterpolator{SingleInterpolator: -1}
	flags := r.byte()
	if r.err != nil {
		return nil, r.err
	}
	b.flags = flags &^ 4
	wire.Flags = flags
	wire.ManagerControlled, wire.OnlyUseHighestWeight = flags&1 != 0, flags&2 != 0
	capacity := r.byte()
	if r.err != nil {
		return nil, r.err
	}

	b.slots = make([]currentBlendSlot, int(capacity))
	for j := range b.slots {
		b.slots[j].time = currentBlendUnset
	}
	wire.ArraySize = uint16(capacity)
	threshold := r.f()
	if r.err != nil {
		return nil, r.err
	}
	b.threshold, wire.WeightThreshold = threshold, threshold
	if b.flags&1 == 0 {

		return nil, unsupportedCurrent("SOURCE unmanaged Blend requires its qualified serialized input owners and native Copy")
	}
	switch b.life.kind {
	case "NiBlendBoolInterpolator":
		value := r.byte()
		if r.err != nil {
			return nil, r.err
		}
		b.boolValue, wire.Value[0] = value, float32(value)
	case "NiBlendFloatInterpolator":
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		b.floatValue, wire.Value[0] = value, value
	}
	return wire, nil
}
