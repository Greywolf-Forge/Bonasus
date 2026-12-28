// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (e *ParticleInstance) worldSpaceSystem(index int) bool {
	if index < len(e.systemStates) && e.systemStates[index].worldSpaceKnown {
		return e.systemStates[index].worldSpace != 0
	}
	return e.particles[index].Template.WorldSpace
}

func (r particleDataOperand) plotSystem() *nap.CurrentPlotParticleSystem {
	if r.values == nil {
		return nil
	}
	return &r.plot
}

func (e *ParticleInstance) collapsedModifierFrames(plot *nap.CurrentPlotParticleSystem, object nap.CurrentAVReference, observed, target particleMeshRef) (a, b lsystem.DefinitionTransform, err error) {
	index, ok := e.byOccurrence[target.occurrence]
	if !target.present || !ok || index < 0 || index >= len(e.particles) || e.currentImport == nil {
		return a, b, errors.New("invalid collapsed particle modifier target")
	}
	worldSpace := e.worldSpaceSystem(index)
	if plot == nil {
		return e.currentImport.CollapsedModifierFrames(object, target.occurrence, worldSpace)
	}
	if !observed.present {
		return a, b, errors.New("missing collapsed Plot modifier object")
	}
	return plot.CollapsedModifierFrames(e.currentImport, observed.occurrence, target.occurrence, worldSpace)
}

func (e *ParticleInstance) UpdateWorld(occurrence int, previous, next lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error) {
	index, ok := e.byOccurrence[occurrence]
	if !ok {
		return next, fmt.Errorf("missing particle world occurrence %d", occurrence)
	}
	if !e.worldSpaceSystem(index) {
		return next, e.updateMeshParticleNodeWorld(index, next)
	}
	globals, ok := e.process.Globals()
	if !ok {
		return next, errors.New("particle world origin is unavailable")
	}

	next.Translation = globals.ConstructorOrigin
	next.Rotation = [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	p := &e.systems[index]
	if e.worldInitialized[index] != 0 && previous.Scale != next.Scale {

		ratio := float32(pc24.X87Div(float64(previous.Scale), float64(next.Scale)))
		for i := uint16(0); i < p.Active; i++ {
			if int(i) >= len(p.Positions) {
				return next, fmt.Errorf("particle World position %d lacks physical storage", i)
			}
			v := &p.Positions[i]
			v.X = float32(pc24.X87Mul(float64(ratio), float64(v.X)))
			v.Y = float32(pc24.X87Mul(float64(ratio), float64(v.Y)))
			v.Z = float32(pc24.X87Mul(float64(ratio), float64(v.Z)))
		}
	}
	e.worldInitialized[index] = 1
	return next, e.updateMeshParticleNodeWorld(index, next)
}
