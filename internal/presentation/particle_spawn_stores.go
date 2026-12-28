// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleSpawnArrayBorrow struct {
	positions                    []nap.NIFVec3
	descriptions                 []nap.NIFParticleDescription
	colors                       []nap.NIFVec4
	radii, sizes, angles, speeds []float32
	axes                         []nap.NIFVec3
}

func borrowParticleSpawnArrays(data *ParticleData) particleSpawnArrayBorrow {
	return particleSpawnArrayBorrow{
		positions: data.Positions, descriptions: data.Descriptions,
		colors: data.Colors, radii: data.Radii, sizes: data.Sizes,
		angles: data.Angles, speeds: data.RotationSpeeds, axes: data.Axes,
	}
}

type particleSpawnChildStorage struct {
	source, destination particleSpawnArrayBorrow
	index, slot         uint16
	position            [3]float32
}

func spawnCopyOptionalScalar(source, destination []float32, index, slot uint16, field string) (bool, error) {
	if source == nil {
		return false, nil
	}
	if destination == nil {
		return false, nil
	}
	if int(index) >= len(source) {
		return false, fmt.Errorf("Spawn %s source read %d lacks reached storage", field, index)
	}
	value := source[index]
	if int(slot) >= len(destination) {
		return false, fmt.Errorf("Spawn %s destination store %d lacks reached storage", field, slot)
	}
	destination[slot] = value
	return true, nil
}

func (p particleColliderModifierPointer) spawnChildStores(now, age float32, velocity [3]float32, activeProcess *ParticleProcess, child *particleSpawnChildStorage) error {
	source, destination := &child.source, &child.destination
	index, slot := child.index, child.slot
	if int(slot) >= len(destination.descriptions) {
		return fmt.Errorf("particle spawn: description %d has no destination", slot)
	}
	description := &destination.descriptions[slot]
	description.Velocity.X = velocity[0]
	description.Velocity.Y = velocity[1]
	description.Velocity.Z = velocity[2]
	description.Age = age

	draw, err := spawnDraw(activeProcess.Random())
	if err != nil {
		return err
	}
	value := pc24.Mul(float64(draw), float64(math.Float32frombits(0x38000100)))
	value = pc24.Sub(value, 0.5)
	variation := p.owner.modifierLinks.inputs[p.record].spawn.lifespanVariation
	if !finiteBirth(variation) {
		return errors.New("particle spawn: lifespan variation must be finite after the fourth child draw")
	}
	value = pc24.Mul(value, float64(variation))
	life := p.owner.modifierLinks.inputs[p.record].spawn.lifespan
	if !finiteBirth(life) {
		return errors.New("particle spawn: lifespan must be finite after the fourth child draw")
	}
	value = pc24.Add(value, float64(life))
	storedLife, err := spawnFiniteSpill(value, "particle spawn: lifespan")
	if err != nil {
		return err
	}
	description.Lifespan = storedLife
	if int(index) >= len(source.descriptions) {
		return fmt.Errorf("particle spawn: parent generation %d is unavailable", index)
	}

	description.Generation = source.descriptions[index].Generation + 1
	if int(slot) >= len(destination.positions) {
		return fmt.Errorf("particle spawn: position %d has no destination", slot)
	}
	destination.positions[slot].X = child.position[0]
	destination.positions[slot].Y = child.position[1]
	destination.positions[slot].Z = child.position[2]

	if source.colors != nil && destination.colors != nil {
		if int(index) >= len(source.colors) {
			return fmt.Errorf("particle spawn: source color %d is unavailable", index)
		}
		if int(slot) >= len(destination.colors) {
			return fmt.Errorf("particle spawn: color %d has no destination", slot)
		}
		destination.colors[slot].X = source.colors[index].X
		destination.colors[slot].Y = source.colors[index].Y
		destination.colors[slot].Z = source.colors[index].Z
		destination.colors[slot].W = source.colors[index].W
	}
	if _, err := spawnCopyOptionalScalar(source.radii, destination.radii, index, slot, "particle spawn: radii"); err != nil {
		return err
	}
	if _, err := spawnCopyOptionalScalar(source.sizes, destination.sizes, index, slot, "particle spawn: sizes"); err != nil {
		return err
	}
	copiedAngle, err := spawnCopyOptionalScalar(source.angles, destination.angles, index, slot, "particle spawn: angles")
	if err != nil {
		return err
	}
	if copiedAngle {

		if int(index) >= len(source.speeds) {
			return fmt.Errorf("particle spawn: source rotation speed %d is unavailable", index)
		}
		speed := source.speeds[index]
		if int(slot) >= len(destination.speeds) {
			return fmt.Errorf("particle spawn: rotation speed %d has no destination", slot)
		}
		destination.speeds[slot] = speed
	}
	if source.axes != nil && destination.axes != nil {
		if int(index) >= len(source.axes) {
			return fmt.Errorf("particle spawn: source axis %d is unavailable", index)
		}
		if int(slot) >= len(destination.axes) {
			return fmt.Errorf("particle spawn: axis %d has no destination", slot)
		}
		destination.axes[slot].X = source.axes[index].X
		destination.axes[slot].Y = source.axes[index].Y
		destination.axes[slot].Z = source.axes[index].Z
	}

	if !finiteBirth(now) || !finiteBirth(description.Age) {
		return errors.New("particle spawn: last update operands must be finite")
	}
	last, err := spawnFiniteSpill(pc24.Sub(float64(now), float64(description.Age)), "particle spawn: last update")
	if err != nil {
		return err
	}
	description.LastUpdate = last
	target, err := p.owner.currentModifierTarget(p.record)
	if err != nil {
		return err
	}
	return p.owner.initializeCurrentParticle(target, slot, activeProcess)
}
