// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentScalarInterpolator struct {
	life                                    currentAnimationLifetime
	record                                  int
	wire                                    KFInterpolator
	data                                    CurrentKeyDataSlot
	floating                                *currentFloatState
	boolean                                 *currentBoolState
	loaded                                  bool
	compact                                 *KFCompactChannel
	compactData                             *currentCompactData
	compactBasis                            *currentCompactBasis
	compactDataPending, compactBasisPending bool
	scalarKnown                             uint8
}

func newCurrentScalarInterpolator(kind string) (*currentScalarInterpolator, error) {
	p := &currentScalarInterpolator{life: currentAnimationLifetime{kind: kind}, record: -1}
	p.wire.Data = -1
	switch kind {
	case "NiFloatInterpolator":

		p.wire.Scalar = -math.MaxFloat32
		p.floating = &currentFloatState{value: -math.MaxFloat32, last: -math.MaxFloat32}
	case "NiBoolInterpolator", "NiBoolTimelineInterpolator":

		p.wire.Scalar = 2
		p.boolean = &currentBoolState{value: 2, last: -math.MaxFloat32, timeline: kind == "NiBoolTimelineInterpolator"}
	default:
		return nil, unsupportedCurrent("CURRENT %s scalar input constructor is not qualified", kind)
	}
	return p, nil
}
func (p *currentScalarInterpolator) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}
func (p *currentScalarInterpolator) release() error {
	if p == nil {
		return nil
	}
	return p.life.release(func() error {
		if p.compact != nil {
			return destroyCurrentCompactOwners(&p.life, p.compactData, p.compactBasis, &p.compactDataPending, &p.compactBasisPending)
		}

		if p.life.phase == 0 {
			if err := p.data.Release(); err != nil {
				return err
			}
			p.life.phase = 1
		}
		p.life.retired = true
		return nil
	})
}
func setCurrentScalarInput(slot **currentScalarInterpolator, p *currentScalarInterpolator) error {
	if *slot == p {
		return nil
	}
	if p != nil && (p.life.terminal || p.life.snapshot) {
		return unsupportedCurrent("CURRENT scalar input store needs a live physical allocation")
	}
	if err := (*slot).release(); err != nil {
		return err
	}
	*slot = p
	return p.retain()
}
func (p *currentScalarInterpolator) prepare() error {
	if p == nil || !p.loaded || p.life.terminal {
		return unsupportedCurrent("CURRENT scalar input is incomplete or terminal")
	}
	if p.compact != nil {
		return p.preparePhysicalCompactFloatSampler()
	}
	keys, err := p.data.Borrow().Track()
	if err != nil {
		return err
	}
	if p.floating != nil {

		if source := p.floating.source; source != nil && source.keys == keys && math.Float32bits(source.value) == math.Float32bits(p.wire.Scalar) {
			return nil
		}
		source, err := admitCurrentFloat(int32(p.record), p.wire.Scalar, keys)
		if err != nil {
			return err
		}
		if d := p.data.Borrow().data; d != nil && len(keys.Keys) != 0 {
			if keys.Mode == 3 {
				if len(d.floatTCB) != len(keys.Keys) || len(d.floatTCBKnown) != len(keys.Keys) {
					return unsupportedCurrent("physical Float admission requires its completed Data Load/Fill")
				}
				if len(keys.Keys) > 1 {
					for _, known := range d.floatTCBKnown {
						if known != 3 {
							return unsupportedCurrent("physical Float admission lacks reached coefficient stores")
						}
					}
				}
			}
			source.derived = d.floatTCB
		}
		p.floating.source = source
	}
	return nil
}
func (p *currentScalarInterpolator) bindPlayback(b *InlinePlayback) error {
	if err := p.prepare(); err != nil {
		return err
	}
	if b == nil {
		return errors.New("CURRENT scalar input has no playback view")
	}
	if p.floating != nil {
		if b.floats == nil {
			b.floats = make(map[int32]*currentFloatState)
		}
		b.floats[int32(p.record)] = p.floating
	}
	if p.boolean != nil {
		if b.bools == nil {
			b.bools = make(map[int32]*currentBoolState)
		}
		b.bools[int32(p.record)] = p.boolean
	}
	return nil
}

func createNativeCurrentScalarInterpolator(source *currentScalarInterpolator, register func(*currentScalarInterpolator, *currentScalarInterpolator) error) (*currentScalarInterpolator, error) {
	if source == nil || source.life.terminal || source.life.snapshot || register == nil {
		return nil, unsupportedCurrent("native scalar input lacks a live source/registration")
	}
	p, err := newCurrentScalarInterpolator(source.life.kind)
	if err != nil {
		return nil, err
	}
	p.record = source.record
	if err = register(source, p); err != nil {
		return p, err
	}
	p.wire = source.wire
	if p.floating != nil {
		p.floating.value = source.floating.value
		p.wire.Scalar = source.floating.value
	}
	if p.boolean != nil {
		p.boolean.value = source.boolean.value
		p.wire.Scalar = float32(source.boolean.value)
	}
	if err = p.data.Set(source.data.Borrow()); err != nil {
		return p, err
	}
	if p.floating != nil {
		p.floating.key = source.floating.key
		p.floating.source = source.floating.source
	}
	if p.boolean != nil {
		p.boolean.key = source.boolean.key
	}
	p.loaded = true
	return p, nil
}
func finishRawCurrentScalarInterpolator(p *currentScalarInterpolator) error {
	if p == nil {
		return nil
	}
	if !p.life.terminal {
		if p.life.references != 0 {
			return errors.New("native scalar unwind reached an owned allocation")
		}
		p.life.terminal = true
	}
	return p.release()
}
