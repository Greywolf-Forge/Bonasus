// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleSpawnCurrent struct {
	generations                        uint16
	percentage                         float32
	minimum, maximum                   uint16
	speedVariation, directionVariation float32
	lifespan, lifespanVariation        float32
	loaded                             bool
}

func newParticleSpawnCurrent(source *nap.NIFParticleSpawn) particleSpawnCurrent {
	s := particleSpawnCurrent{generations: 1, percentage: 1, minimum: 1, maximum: 1}
	if source != nil {
		s.generations = source.Generations
		s.percentage = source.Percentage
		s.minimum = source.Minimum
		s.maximum = source.Maximum
		s.speedVariation = source.SpeedVariation
		s.directionVariation = source.DirectionVariation
		s.lifespan = source.Lifespan
		s.lifespanVariation = source.LifespanVariation
		s.loaded = true
	}
	return s
}

type particleSpawnPrefixError struct {
	cause  error
	random *graphicscrt.Stream
}

func (e *particleSpawnPrefixError) Error() string { return e.cause.Error() }
func (e *particleSpawnPrefixError) Unwrap() error { return e.cause }

type particleSpawnChildBoundary struct {
	count uint16
	cause error
}

func (e *particleSpawnChildBoundary) Error() string {
	return fmt.Sprintf("Spawn selected count %d retains an unfinished child prefix: %v", e.count, e.cause)
}
func (e *particleSpawnChildBoundary) Unwrap() error { return e.cause }

type particleSpawnRandomFailure struct{ cause error }

func (e *particleSpawnRandomFailure) Error() string { return e.cause.Error() }
func (e *particleSpawnRandomFailure) Unwrap() error { return e.cause }

func spawnDraw(random *graphicscrt.Stream) (uint16, error) {
	cursor, ok := random.Begin()
	if !ok {
		return 0, &particleSpawnRandomFailure{cause: errors.New("Spawn rand requires the established graphics CRT stream")}
	}
	draw := cursor.Draw()
	if !cursor.Commit() {
		return 0, &particleSpawnRandomFailure{cause: errors.New("Spawn rand lost ownership of the current graphics CRT stream")}
	}
	return draw, nil
}

func particleSpawnCount(draw, minimum, maximum uint16) uint16 {
	difference := int32(maximum) - int32(minimum)
	product := pc24.Mul(float64(draw), float64(difference))
	value := pc24.Mul(product, float64(math.Float32frombits(0x38000100)))
	stored := float32(value)
	extra := int32(value)
	if math.Mod(float64(stored), 1) > 0.5 {
		extra++
	}
	count := uint16(int32(minimum) + extra)
	if count == 0 {
		count = 1
	}
	return count
}

func (p particleColliderModifierPointer) spawnCurrent(now, contactTime float32, index uint16, systemOwner *ParticleInstance, system particleMeshRef, activeProcess *ParticleProcess, activeImport *nap.CurrentImport) error {
	if p.owner == nil {
		return errors.New("Spawn event lacks its raw physical Modifier owner")
	}
	input, ok := p.owner.modifierLinks.inputs[p.record]
	physical := p.owner.modifierLinks.physical[p.record]
	payload := p.owner.modifierLinks.payloads[p.record]
	if !ok || input.kind != "NiPSysSpawnModifier" || !input.spawn.loaded || physical.IsNull() || physical.Type() != input.kind || payload == nil || payload.nameFreed {
		return errors.New("Spawn event requires its live loaded physical SpawnModifier")
	}
	if systemOwner == nil || !system.present {
		return errors.New("Spawn event reaches a NULL argument System")
	}
	data, err := systemOwner.borrowCurrentSystemData(system)
	if err != nil {
		return err
	}
	if data.retired || int(index) >= len(data.Descriptions) {
		return fmt.Errorf("Spawn generation read %d lacks live Description storage", index)
	}
	if data.Descriptions[index].Generation >= p.owner.modifierLinks.inputs[p.record].spawn.generations {
		return nil
	}
	random := activeProcess.Random()
	if random == nil || p.owner.process.Random() != random || systemOwner.process.Random() != random {
		return errors.New("Spawn rand requires one actual graphics CRT Stream across its physical owners")
	}
	draw, err := spawnDraw(random)
	if err != nil {
		return err
	}
	percentage := p.owner.modifierLinks.inputs[p.record].spawn.percentage
	if math.IsNaN(float64(percentage)) || math.IsInf(float64(percentage), 0) {
		return &particleSpawnPrefixError{cause: errors.New("Spawn chance exceeds its qualified finite comparison domain"), random: random}
	}
	chance := pc24.Mul(float64(draw), float64(math.Float32frombits(0x38000100)))
	if chance > float64(percentage) {
		return nil
	}
	minimum := p.owner.modifierLinks.inputs[p.record].spawn.minimum
	draw, err = spawnDraw(random)
	if err != nil {
		return err
	}
	maximum := p.owner.modifierLinks.inputs[p.record].spawn.maximum
	count := particleSpawnCount(draw, minimum, maximum)
	for child := uint32(0); child < uint32(count); child++ {
		if err := p.spawnChildPrefix(now, contactTime, index, systemOwner, system, activeProcess, activeImport); err != nil {
			child := &particleSpawnChildBoundary{count: count, cause: err}
			var uncertain *particleSpawnRandomFailure
			if errors.As(err, &uncertain) {
				return child
			}
			return &particleSpawnPrefixError{cause: child, random: random}
		}
	}
	return nil
}
