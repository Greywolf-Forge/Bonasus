// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentParticleSystemRuntime interface {
	RequestCurrentParticleSystemReset(target CurrentAVReference) error
	UpdateCurrentParticleSystem(target CurrentAVReference, at float32) error
}

func isCurrentParticleSystemControllerKind(kind string) bool {
	return kind == "NiPSysResetOnLoopCtlr" || kind == "NiPSysUpdateCtlr"
}

func (i *CurrentImport) samplePhysicalParticleSystemController(id int32, caller float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || !isCurrentParticleSystemControllerKind(records[id].Type) {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	return true, ref.controller.updatePhysicalParticleSystemController(caller, i.tree.clock)
}

func currentParticleSystemRuntimeForTarget(target CurrentAVReference) (CurrentParticleSystemRuntime, error) {
	if err := target.live(); err != nil {
		return nil, err
	}
	node := target.node
	if node.record.Type != "NiParticleSystem" && node.record.Type != "NiMeshParticleSystem" {
		return nil, unsupportedCurrent("particle controller Target requires its concrete System v88/EC receiver")
	}
	if node.origin == nil {
		return nil, unsupportedCurrent("particle controller Target lacks its actual runtime")
	}
	runtime, ok := node.origin.runtime.(CurrentParticleSystemRuntime)
	if !ok {
		return nil, unsupportedCurrent("particle controller Target lacks its typed System runtime")
	}
	return runtime, nil
}

func (c *currentTimeController) updatePhysicalParticleSystemController(caller float32, cache *InlineTimeCache) error {
	if c == nil || c.life.terminal || c.life.snapshot || !c.loaded || !c.linked ||
		c.particle == nil || c.state != &c.particle.clock {
		return unsupportedCurrent("physical particle System controller lacks its live clock owner")
	}
	return c.updateParticleSystemController(caller, cache,
		func(node *plotCurrentAV) error {
			target := CurrentAVReference{node: node}
			runtime, err := currentParticleSystemRuntimeForTarget(target)
			if err != nil {
				return err
			}
			return runtime.RequestCurrentParticleSystemReset(target)
		},
		func(node *plotCurrentAV, at float32) error {
			target := CurrentAVReference{node: node}
			runtime, err := currentParticleSystemRuntimeForTarget(target)
			if err != nil {
				return err
			}
			return runtime.UpdateCurrentParticleSystem(target, at)
		})
}

func (c *currentTimeController) updateParticleSystemController(caller float32, cache *InlineTimeCache, reset func(*plotCurrentAV) error, update func(*plotCurrentAV, float32) error) error {
	switch c.life.kind {
	case "NiPSysResetOnLoopCtlr":
		c.clock.Flags &^= 6
		if c.target == nil {
			return nil
		}
		_, changed, err := c.state.checkTime(c.clock, caller, cache)
		if err != nil || !changed {
			return err
		}
		if c.particle.previous == -math.MaxFloat32 {
			c.particle.previous = c.state.scaled
		}
		if c.particle.previous > c.state.scaled {

			target := c.target
			if err := reset(target); err != nil {
				return err
			}
		}
		c.particle.previous = c.state.scaled
		return nil
	case "NiPSysUpdateCtlr":
		c.clock.Start, c.clock.Stop = -math.MaxFloat32, math.MaxFloat32
		c.clock.Flags = (c.clock.Flags &^ 2) | 4
		_, changed, err := c.state.checkTime(c.clock, caller, cache)
		if err != nil {
			return err
		}
		target := c.target
		c.clock.Stop, c.clock.Start = 0, 0
		if target == nil || !changed {
			return nil
		}
		return update(target, c.state.scaled)
	default:
		return unsupportedCurrent("physical %s is not a particle System clock controller", c.life.kind)
	}
}

type CurrentParticleSystemClockObservation struct {
	Flags                                      uint16
	Start, Stop                                float32
	First, Last, Accumulated, Scaled, Previous float32
	Forced, HasPrevious                        bool
}

func (r CurrentControllerReference) ParticleSystemClock() (CurrentParticleSystemClockObservation, error) {
	c := r.controller
	if c == nil || c.life.terminal || c.life.snapshot || !isCurrentParticleSystemControllerKind(c.life.kind) ||
		c.particle == nil || c.state != &c.particle.clock {
		return CurrentParticleSystemClockObservation{}, unsupportedCurrent("particle System clock observation lacks its physical controller")
	}
	out := CurrentParticleSystemClockObservation{
		Flags: c.clock.Flags, Start: c.clock.Start, Stop: c.clock.Stop,
		First: c.state.first, Last: c.state.last, Accumulated: c.state.accumulated, Scaled: c.state.scaled,
		Forced: c.state.forced, HasPrevious: c.life.kind == "NiPSysResetOnLoopCtlr",
	}
	if out.HasPrevious {
		out.Previous = c.particle.previous
	}
	return out, nil
}
