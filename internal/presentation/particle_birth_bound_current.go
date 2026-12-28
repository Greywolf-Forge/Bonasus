// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

type particleBoundBirthFrame struct {
	owner                                  *ParticleInstance
	emitter                                int32
	controller, system                     int32
	sourcePath, sourceSHA256, emitterClass string
	data                                   nap.CurrentParticleDataReference
	operand                                particleDataOperand
	plot                                   *nap.CurrentPlotParticleSystem
	positions                              []nap.NIFVec3
	colors                                 []nap.NIFVec4
	radii, sizes                           []float32
	random                                 *graphicscrt.Stream
	phase                                  string
	offset                                 int
	slot                                   uint16
	reserved                               bool
	draws                                  int
	emitted                                nap.NIFEmitterParameters
	completed                              int
	first                                  nap.NIFVec3
}

type particleBoundBirthPrefixError struct {
	cause  error
	frame  *particleBoundBirthFrame
	random *graphicscrt.Stream
}

func (e *particleBoundBirthPrefixError) Error() string {
	f := e.frame
	role := "physical"
	if f.plot != nil {
		role = "copied"
	}

	return fmt.Sprintf("emitter %s stopped at offset %d: %v [asset=%q sha256=%s emitter=%d class=%s role=%s controller=%d system=%d]",
		f.phase, f.offset, e.cause, f.sourcePath, f.sourceSHA256, f.emitter, f.emitterClass, role, f.controller, f.system)
}
func (e *particleBoundBirthPrefixError) Unwrap() error { return e.cause }

type particleBoundBirthRandomConflict struct{ cause error }

func (e *particleBoundBirthRandomConflict) Error() string { return e.cause.Error() }
func (e *particleBoundBirthRandomConflict) Unwrap() error { return e.cause }

func (f *particleBoundBirthFrame) header(phase string) error {
	f.phase = phase
	e := f.owner
	if e == nil || e.currentImport == nil || e.currentImport.Runtime() != e {
		return errors.New("bound emitter requires its actual CURRENT import")
	}
	if f.plot != nil {
		_, _, err := (particleSystemReceiver{instance: e, plot: f.plot}).modifier(f.emitter, "bound copied emitter")
		return err
	}
	ref := e.modifierLinks.physical[f.emitter]
	payload := e.modifierLinks.payloads[f.emitter]
	if ref.IsNull() || payload == nil || payload.instance != e || payload.record != f.emitter || payload.nameFreed {
		return errors.New("bound emitter lacks its live physical Modifier payload")
	}
	count, err := ref.ReferenceCount()
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("bound emitter reaches its terminal physical this")
	}
	return nil
}

func (f *particleBoundBirthFrame) parameters(phase string) (*nap.NIFEmitterParameters, error) {
	if err := f.header(phase); err != nil {
		return nil, err
	}
	e := f.owner
	if e.source == nil || e.source.Walk == nil || f.emitter < 0 || int(f.emitter) >= len(e.source.Walk.Records) {
		return nil, errors.New("bound emitter lacks its retained loaded record")
	}
	record := &e.source.Walk.Records[f.emitter]
	var kind string
	if f.plot == nil {
		kind = e.modifierLinks.physical[f.emitter].Type()
	} else {
		kind = e.modifierLinks.inputs[f.emitter].kind
	}
	if record.Type != kind || record.Modifier == nil {
		return nil, errors.New("bound emitter loaded class does not match its physical this")
	}
	switch {
	case record.Modifier.Volume != nil:
		f.emitted = record.Modifier.Volume.NIFEmitterParameters
	case record.Modifier.Mesh != nil:
		f.emitted = record.Modifier.Mesh.NIFEmitterParameters
	default:
		return nil, errors.New("bound emitter has no qualified loaded scalar suffix")
	}
	if input, found := e.modifierLinks.inputs[f.emitter]; found {
		input.storeEmitter(&f.emitted)
	}
	return &f.emitted, nil
}

func (f *particleBoundBirthFrame) liveData(phase string) (*ParticleData, error) {
	f.phase = phase
	var data *ParticleData
	var err error
	if f.plot == nil {
		data, err = borrowCurrentParticleData(f.data)
	} else {
		data, err = f.operand.borrow()
	}
	if err != nil {
		return nil, fmt.Errorf("captured entry Data: %w", err)
	}
	return data, nil
}

func (f *particleBoundBirthFrame) draw(phase string) (uint16, error) {
	f.phase = phase
	draw, err := spawnDraw(f.random)
	if err != nil {
		return 0, &particleBoundBirthRandomConflict{cause: err}
	}
	f.draws++
	return draw, nil
}

func sameParticleBirthStorage[T any](captured, current []T) bool {
	if captured == nil || current == nil {
		return captured == nil && current == nil
	}
	if len(captured) == 0 {
		return len(current) == 0
	}
	return len(current) >= len(captured) && &captured[0] == &current[0]
}

func (f *particleBoundBirthFrame) captureEntryData() error {
	target, err := f.owner.currentModifierTarget(f.emitter)
	if err != nil {
		return err
	}
	if f.plot != nil {
		receiver, err := f.owner.plotBirthTarget(target)
		if err != nil {
			return err
		}
		state, _, err := receiver.state()
		if err != nil {
			return err
		}
		operand, err := receiver.captureData(state)
		if err != nil {
			return err
		}
		data, err := operand.borrow()
		if err != nil {
			return err
		}
		f.operand = operand
		f.positions, f.colors, f.radii, f.sizes = data.Positions, data.Colors, data.Radii, data.Sizes
		return nil
	}
	data, err := f.owner.borrowCurrentSystemData(target)
	if err != nil {
		return err
	}
	f.data = data.current
	f.positions, f.colors, f.radii, f.sizes = data.Positions, data.Colors, data.Radii, data.Sizes
	return nil
}

func (f *particleBoundBirthFrame) initialize(slot uint16) error {
	f.phase = "refresh target"
	target, err := f.owner.currentModifierTarget(f.emitter)
	if err != nil {
		return err
	}
	f.phase = "initialize particle"
	init := particleInitialization{ParticleProcess: f.owner.process, draws: &f.draws}
	if f.plot != nil {
		return f.owner.initializePlotParticle(target, slot, init)
	}
	return f.owner.initializeCurrentParticleWithDraws(target, slot, init)
}

func (s *particleEmitter) birthBoundCurrent(d *nap.EmissionDemand) (bool, error) {
	return s.birthBound(d, nil)
}

func (s *particleEmitter) birthBound(d *nap.EmissionDemand, plot *nap.CurrentPlotParticleSystem) (accepted bool, returned error) {
	if s == nil || s.parent == nil || d == nil {
		return false, errors.New("bound emitter lacks its reached caller")
	}
	e := s.parent
	f := &particleBoundBirthFrame{owner: e, emitter: d.Modifier, plot: plot, controller: d.Controller, system: d.System}
	if e.source != nil {
		f.sourcePath, f.sourceSHA256 = e.source.Source.Path, e.source.SHA256
		if e.source.Walk != nil && d.Modifier >= 0 && int(d.Modifier) < len(e.source.Walk.Records) {
			f.emitterClass = e.source.Walk.Records[d.Modifier].Type
		}
	}
	defer func() {
		if returned != nil {
			random := f.random
			if random == nil {
				random = e.process.Random()
			}
			returned = &particleBoundBirthPrefixError{cause: returned, frame: f, random: random}
		}
	}()
	if err := f.header("get target"); err != nil {
		return false, err
	}
	if err := f.captureEntryData(); err != nil {
		return false, err
	}
	count := uint16(len(d.Offsets))
	if count == 0 {
		return true, nil
	}
	f.random = e.process.Random()
	if f.random == nil {
		return false, nil
	}
	before, known := f.random.State()
	if !known {
		return false, nil
	}
	one, two := math.Float32frombits(0x38000100), math.Float32frombits(0x38800100)
	for f.offset = 0; f.offset < int(count); f.offset++ {
		f.reserved = false
		off := d.Offsets[f.offset]
		draw, err := f.draw("draw lifespan")
		if err != nil {
			return false, err
		}
		p, err := f.parameters("read lifespan")
		if err != nil {
			return false, err
		}
		life := particleBirthVary(draw, one, .5, p.LifespanVariation, p.Lifespan)
		if !finiteBirth(off) || !finiteBirth(life) {
			return false, errors.New("bound birth life/offset exceeds the qualified finite domain")
		}
		if off > life {
			continue
		}

		data, err := f.liveData("read particle counts")
		if err != nil {
			return false, err
		}
		var slot uint16
		added := data.Added
		if added == 0 {
			slot = data.Active
			maximum, err := f.maximum()
			if err != nil {
				return false, err
			}
			full := slot >= maximum
			data.Base = slot
			if full {
				break
			}
			data.Added = 1
		} else {
			next := uint32(data.Base) + uint32(added)
			maximum, err := f.maximum()
			if err != nil {
				return false, err
			}
			if next >= uint32(maximum) {
				break
			}
			data.Added = added + 1
			slot = uint16(next)
		}
		f.slot, f.reserved = slot, true
		if slot == 0xffff {
			break
		}
		descriptions := data.Descriptions

		draw, err = f.draw("draw speed")
		if err != nil {
			return false, err
		}
		p, err = f.parameters("read speed")
		if err != nil {
			return false, err
		}
		speed := particleBirthVary(draw, one, .5, p.SpeedVariation, p.Speed)
		draw, err = f.draw("draw declination")
		if err != nil {
			return false, err
		}
		if _, err = f.parameters("read declination"); err != nil {
			return false, err
		}
		input, err := e.currentEmitterFloatInput(d.Modifier)
		if err != nil {
			return false, err
		}
		declination := particleBirthVary(draw, two, 1, input.declinationVariation, input.declination)
		draw, err = f.draw("draw planar angle")
		if err != nil {
			return false, err
		}
		p, err = f.parameters("read planar angle")
		if err != nil {
			return false, err
		}
		input, err = e.currentEmitterFloatInput(d.Modifier)
		if err != nil {
			return false, err
		}
		planar := particleBirthVary(draw, two, 1, p.PlanarAngleVariation, input.planarAngle)

		data, err = f.liveData("read generation")
		if err != nil {
			return false, err
		}
		if !sameParticleBirthStorage(descriptions, data.Descriptions) || int(slot) >= len(descriptions) {
			return false, errors.New("bound birth reached unavailable Description storage")
		}
		description := &descriptions[slot]
		description.Generation = 0
		if !finiteBirth(speed) || !finiteBirth(declination) || !finiteBirth(planar) ||
			math.Abs(float64(declination)) >= 0x1p63 || math.Abs(float64(planar)) >= 0x1p63 {
			return false, errors.New("bound birth velocity exceeds the qualified x87 argument domain")
		}
		vx, vy, vz := particlemath.Velocity(declination, planar, speed)
		if !finiteBirth(vx) || !finiteBirth(vy) || !finiteBirth(vz) {
			return false, errors.New("bound birth velocity backend or finite result unavailable")
		}
		description.Velocity.X = vx
		description.Velocity.Y = vy
		description.Age = off
		description.Velocity.Z = vz
		description.Lifespan = life

		data, err = f.liveData("get emission outputs")
		if err != nil {
			return false, err
		}
		if !sameParticleBirthStorage(f.positions, data.Positions) || int(slot) >= len(f.positions) {
			return false, errors.New("bound birth v50 lacks captured Position storage")
		}
		point, velocity := meshVector(f.positions[slot]), meshVector(description.Velocity)
		geometryError := f.positionVelocity(&point, &velocity)

		f.positions[slot] = nap.NIFVec3{X: point[0], Y: point[1], Z: point[2]}
		description.Velocity = nap.NIFVec3{X: velocity[0], Y: velocity[1], Z: velocity[2]}
		if geometryError != nil {
			return false, geometryError
		}

		if f.colors != nil {
			data, err = f.liveData("write color")
			if err != nil {
				return false, err
			}
			if !sameParticleBirthStorage(f.colors, data.Colors) || int(slot) >= len(f.colors) {
				return false, errors.New("bound birth reached unavailable captured Color storage")
			}
			p, err = f.parameters("read initial color")
			if err != nil {
				return false, err
			}
			f.colors[slot] = p.InitialColor
		}
		if f.radii != nil {
			draw, err = f.draw("draw radius")
			if err != nil {
				return false, err
			}
			p, err = f.parameters("read radius")
			if err != nil {
				return false, err
			}
			input, err = e.currentEmitterFloatInput(d.Modifier)
			if err != nil {
				return false, err
			}
			radius := particleBirthVary(draw, two, 1, p.RadiusVariation, input.initialRadius)
			if !finiteBirth(radius) {
				return false, errors.New("bound birth radius exceeds the qualified finite domain")
			}
			data, err = f.liveData("write radius")
			if err != nil {
				return false, err
			}
			if data.retirePhase != 0 || !sameParticleBirthStorage(f.radii, data.Radii) || int(slot) >= len(f.radii) {
				return false, errors.New("bound birth reached unavailable captured Radius storage")
			}
			f.radii[slot] = radius
		}
		if f.sizes != nil {
			data, err = f.liveData("write size")
			if err != nil {
				return false, err
			}
			if data.retirePhase != 0 || !sameParticleBirthStorage(f.sizes, data.Sizes) || int(slot) >= len(f.sizes) {
				return false, errors.New("bound birth reached unavailable captured Size storage")
			}
			f.sizes[slot] = 1
		}
		f.phase = "set last update"
		if !finiteBirth(d.SystemTime) || !finiteBirth(description.Age) {
			return false, errors.New("bound birth LastUpdate exceeds the qualified finite domain")
		}
		description.LastUpdate = float32(d.SystemTime - description.Age)
		if f.completed == 0 {
			f.first = f.positions[slot]
		}
		if err := f.initialize(slot); err != nil {
			return false, err
		}
		f.completed++
	}
	after, _ := f.random.State()
	s.last = CityBirthReport{System: d.System, Modifier: d.Modifier, SystemTime: d.SystemTime,
		Before: before, After: after, Slots: f.completed, Draws: f.draws, FirstPosition: f.first}
	s.batches++
	s.draws += uint64(f.draws)
	s.born += uint64(f.completed)
	return true, nil
}
