// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type particleDragParameters struct {
	axis                            [3]float32
	percentage, rangeLimit, falloff float32
}

func applyParticleDrag(p *ParticleData, now float32, parameters *particleDragParameters, objectPresent bool, relative func() (lsystem.DefinitionTransform, error)) error {
	if parameters == nil {
		return errors.New("Drag Update lacks its loaded fields")
	}

	if !(parameters.percentage > 0) {
		return nil
	}
	if p == nil {
		return errors.New("Drag Update has no caller Data")
	}
	if p.Active == 0 || !objectPresent {
		return nil
	}
	if relative == nil {
		return errors.New("Drag Update has no reached World receiver")
	}
	world, err := relative()
	if err != nil {
		return err
	}
	axis := meshNormalizeExact(lsystem.RotateInstanceVector(world.Rotation, parameters.axis, lsystem.DefinitionPrecision24))
	a := [3]float64{float64(axis[0]), float64(axis[1]), float64(axis[2])}
	squared := float32(pc24.Add(pc24.Add(pc24.Mul(a[2], a[2]), pc24.Mul(a[1], a[1])), pc24.Mul(a[0], a[0])))
	span := float32(pc24.Sub(float64(parameters.falloff), float64(parameters.rangeLimit)))
	for index := 0; index < int(p.Active); index++ {
		if index >= len(p.Positions) {
			return fmt.Errorf("Drag position %d is outside caller Data", index)
		}
		position := p.Positions[index]
		if index >= len(p.Descriptions) {
			return fmt.Errorf("Drag description %d is outside caller Data", index)
		}
		description := &p.Descriptions[index]
		delta := [3]float64{
			pc24.Sub(float64(position.X), float64(world.Translation[0])),
			pc24.Sub(float64(position.Y), float64(world.Translation[1])),
			pc24.Sub(float64(position.Z), float64(world.Translation[2])),
		}
		distance := float32(pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(delta[2], delta[2]), pc24.Mul(delta[1], delta[1])), pc24.Mul(delta[0], delta[0]))))
		elapsed := float32(pc24.Mul(pc24.Sub(float64(now), float64(description.LastUpdate)), float64(math.Float32frombits(0x41f0000f))))
		percentage := parameters.percentage
		if distance > parameters.rangeLimit {
			if distance >= parameters.falloff {
				continue
			}
			attenuation := pc24.Sub(1, pc24.Div(pc24.Sub(float64(distance), float64(parameters.rangeLimit)), float64(span)))
			percentage = float32(pc24.Mul(attenuation, float64(percentage)))
		}

		if squared == 0 {
			return errors.New("Drag reached a singular axis projection")
		}
		old := [3]float64{float64(description.Velocity.X), float64(description.Velocity.Y), float64(description.Velocity.Z)}
		dot := pc24.Add(pc24.Add(pc24.Mul(a[2], old[2]), pc24.Mul(a[1], old[1])), pc24.Mul(a[0], old[0]))
		quotient := pc24.Div(dot, float64(squared))
		if !(pc24.Mul(float64(elapsed), float64(percentage)) > 1) {
			quotient = pc24.Mul(pc24.Mul(quotient, float64(elapsed)), float64(percentage))
		}
		correction := -quotient
		x := pc24.Mul(a[0], correction)
		y := float32(pc24.Mul(a[1], correction))
		z := float32(pc24.Mul(a[2], correction))
		next := float32(pc24.Add(x, old[0]))
		if !finiteBirth(next) {
			return errors.New("nonfinite Drag velocity X")
		}
		description.Velocity.X = next
		next = float32(pc24.Add(float64(y), old[1]))
		if !finiteBirth(next) {
			return errors.New("nonfinite Drag velocity Y")
		}
		description.Velocity.Y = next
		next = float32(pc24.Add(float64(z), old[2]))
		if !finiteBirth(next) {
			return errors.New("nonfinite Drag velocity Z")
		}
		description.Velocity.Z = next
	}
	return nil
}

func (s *particleEmitter) drag(modifier *particleModifier, now float32) error {
	if s == nil || s.parent == nil || modifier == nil || modifier.source == nil {
		return errors.New("Drag Update lacks its actual Modifier")
	}
	id := int32(modifier.source.Index)
	input, exists := s.parent.modifierLinks.inputs[id]
	if !exists || input.drag == nil {
		return errors.New("Drag Update lacks its constructed input")
	}
	drag := input.drag
	return applyParticleDrag(s.data, now, &drag.parameters, drag.hasObject(), func() (lsystem.DefinitionTransform, error) {

		object, err := drag.world(s.parent)
		if err != nil {
			return object, err
		}
		target, err := s.parent.currentModifierTarget(id)
		if err != nil {
			return object, err
		}
		if !target.present {
			return object, errors.New("Drag has a NULL current Target")
		}
		system, err := s.parent.World(target.occurrence)
		if err != nil {
			return system, err
		}
		inverse, err := lsystem.InverseInstanceTransform(system, lsystem.DefinitionPrecision24)
		if err != nil {
			return inverse, err
		}
		return lsystem.ComposeInstanceTransform(inverse, object, lsystem.DefinitionPrecision24)
	})
}
