// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (c *nativeInlineCopy) controllerTarget(source *plotCurrentAV) (*plotCurrentAV, error) {
	if source == nil || c.source == nil || c.target == nil || source.origin != c.source {
		return nil, nil
	}
	occurrence := source.occurrence
	if occurrence < 0 || occurrence >= len(c.source.occurrences) {
		return nil, nil
	}
	oldID := c.source.occurrences[occurrence]
	if c.source.tree == nil || oldID < 0 || oldID >= len(c.source.tree.nodes) || c.source.tree.nodes[oldID] != source {

		var slot *plotCurrentAV
		nodes, inBounds := 0, false
		if c.source.tree != nil {
			nodes = len(c.source.tree.nodes)
			inBounds = oldID >= 0 && oldID < nodes
			if inBounds {
				slot = c.source.tree.nodes[oldID]
			}
		}
		kind := ""
		if source.record != nil {
			kind = source.record.Type
		}
		lifetime := func(node *plotCurrentAV) string {
			if node == nil || node.effectLifetime == nil {
				return "present=false"
			}
			life := node.effectLifetime
			return fmt.Sprintf("present=true refs=%d terminal=%t retired=%t phase=%q",
				life.references, life.terminal, life.retired, life.phase)
		}
		return nil, fmt.Errorf("native controller Target lost its source physical identity: record=%d type=%q occurrence=%d oldID=%d tree=%t nodes=%d inBounds=%t slotPresent=%t same=%t sourceLife={%s} slotLife={%s}",
			source.source, kind, occurrence, oldID, c.source.tree != nil, nodes, inBounds, slot != nil, slot == source,
			lifetime(source), lifetime(slot))
	}

	id, found := c.objectCopies[oldID]
	if !found {
		return nil, nil
	}
	if !c.target.tree.valid(id) {
		return nil, errors.New("native controller Target registration has no constructed AV")
	}
	return c.target.tree.nodes[id], nil
}
func (c *nativeInlineCopy) controllerPropertyTarget(source *currentPropertyLifetime) (*currentPropertyLifetime, error) {
	return c.properties[source], nil
}
func (c *nativeInlineCopy) registerController(source, fresh *currentTimeController) error {
	c.controllerCopies[source] = fresh
	fresh.recordOwner = source.recordOwner
	if source.recordOwner != c.source.Identity() {
		return nil
	}
	fresh.recordOwner = c.target.Identity()
	if c.playback == nil || c.source.controls == nil {
		return nil
	}
	for j, old := range c.source.controls.source.channels {
		if old.controller != int32(source.record) {
			continue
		}
		if c.controllers[old.controller] {
			return unsupportedCurrent("native playback repeats direct controller record %d", old.controller)
		}
		if j >= len(c.source.controls.states) {
			return errors.New("native controller has no clock bank member")
		}
		c.controllers[old.controller] = true
		channel := old
		channel.physicalController = fresh
		channel.clock = source.clock
		c.playback.source.channels = append(c.playback.source.channels, channel)
		c.playback.states = append(c.playback.states, *fresh.state)
		fresh.state = &c.playback.states[len(c.playback.states)-1]
		if fresh.legacyLookAt != nil {
			if c.playback.legacyLookAts == nil {
				c.playback.legacyLookAts = make(map[int32]*currentLegacyLookAt)
			}
			c.playback.legacyLookAts[old.controller] = fresh.legacyLookAt
		}
		if fresh.texture != nil {
			if c.playback.textureControllers == nil {
				c.playback.textureControllers = make(map[int32]*currentTextureController)
			}
			c.playback.textureControllers[old.controller] = fresh.texture
		}
		return nil
	}
	if old := c.source.lightControls[int32(source.record)]; old != nil {
		if c.target.lightControls == nil {
			c.target.lightControls = make(map[int32]*currentLightController)
		}
		next := *old
		next.channel.physicalController = fresh
		next.channel.clock = source.clock
		next.state = *fresh.state
		c.target.lightControls[int32(source.record)] = &next
		fresh.state = &next.state
	}
	return nil
}
func (c *nativeInlineCopy) directController(source *currentTimeController) (*currentTimeController, error) {
	if source == nil {
		return nil, nil
	}
	fresh, err := createNativeCurrentControllerWithHostInitialization(source, c, c.policy.hostInitialization)
	if err != nil {
		return fresh, err
	}
	if fresh.input != nil && c.playback != nil {
		for j := range c.playback.source.channels {
			ch := &c.playback.source.channels[j]
			if ch.physicalController == fresh {
				if fresh.input.lookAt != nil {
					if err = fresh.input.bindLookAtPlayback(c.playback, ch); err != nil {
						return fresh, err
					}
				}
				if ch.transformInput != nil && ch.transformInput.constructed {

					input := fresh.input
					if fresh.life.kind != "NiTransformController" || int32(fresh.record) != ch.controller ||
						input.record != -1 || input.life.terminal || !input.loaded || source.input == nil ||
						input == source.input || input.sampled == nil || input.sampled == source.input.sampled ||
						input.sampled.source == nil || !input.sampled.source.constructed ||
						input.sampled.source.record != ch.controller {
						return fresh, unsupportedCurrent("native legacy Transform lost its copied physical sampler")
					}
					input.rebindTransformPlayback(c.playback, ch)
				} else if err = fresh.input.bindTransformPlayback(c.playback, ch); err != nil {
					return fresh, err
				}
			}
		}
	}
	if (fresh.life.kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(fresh.life.kind)) && c.playback != nil {

		if err = c.playback.aliasPhysicalParticleInputs(fresh, false); err != nil {
			return fresh, err
		}
	} else if fresh.life.kind == "NiPSysModifierActiveCtlr" && c.playback != nil {
		if fresh.scalar != nil {
			if err = fresh.scalar.prepare(); err != nil {
				return fresh, err
			}
		}
		if err = c.playback.aliasPhysicalModifierActive(fresh, false); err != nil {
			return fresh, err
		}
	} else if fresh.scalar != nil && c.playback != nil {
		if err = fresh.scalar.bindPlayback(c.playback); err != nil {
			return fresh, err
		}

		for j := range c.playback.source.channels {
			ch := &c.playback.source.channels[j]
			if ch.physicalController == fresh && (ch.floatInput != nil || fresh.floatExtra != nil) {
				ch.floatInput = fresh.scalar.floating.source
			}
		}
	}
	if fresh.morph != nil && c.playback != nil {
		c.playback.aliasNativeMorph(fresh)
	}
	if fresh.point3 != nil && c.playback != nil {
		for j := range c.playback.source.channels {
			ch := &c.playback.source.channels[j]
			if ch.physicalController == fresh && ch.pointInput != nil {
				if err = fresh.point3.bindPoint3Playback(c.playback); err != nil {
					return fresh, err
				}
				ch.pointInput = fresh.point3.sampled.source
			}
		}
	}
	if c.target != nil && fresh.recordOwner == c.target.identity {
		if control := c.target.lightControls[int32(source.record)]; control != nil {
			if fresh.scalar != nil && fresh.scalar.floating != nil {
				control.channel.floatInput = fresh.scalar.floating.source
			}
			if fresh.life.kind == "NiLightColorController" {
				control.channel.colorTarget = fresh.colorTarget
				control.channel.pointInput = nil
				if fresh.point3 != nil {
					if err = fresh.point3.bindPoint3Playback(c.playback); err != nil {
						return fresh, err
					}
					control.channel.pointInput = fresh.point3.sampled.source
				}
			}
		}
	}
	return fresh, nil
}
func (c *nativeInlineCopy) controllerScalar(source *currentScalarInterpolator, direct bool) (*currentScalarInterpolator, error) {
	if source == nil {
		return nil, nil
	}
	if !direct {
		if value := c.scalarCopies[source]; value != nil {
			return value, nil
		}
	}
	if source.compact != nil {
		return createNativeCurrentCompactFloatInterpolator(source, c)
	}
	return createNativeCurrentScalarInterpolator(source, func(old, fresh *currentScalarInterpolator) error { c.scalarCopies[old] = fresh; return nil })
}
func (c *nativeInlineCopy) controllerInput(source *currentTransformInterpolator) (*currentTransformInterpolator, error) {
	if source == nil {
		return nil, nil
	}
	if value := c.transformCopies[source]; value != nil {
		return value, nil
	}
	if source.lookAt != nil {
		return c.createLookAt(source)
	}
	if source.path != nil {
		return c.createPath(source)
	}
	if source.compact != nil {
		return createNativeCurrentCompactTransformInterpolator(source, c)
	}
	return createNativeCurrentTransformInterpolator(source, func(old, fresh *currentTransformInterpolator) error { c.transformCopies[old] = fresh; return nil })
}
func (c *nativeInlineCopy) copyPhysicalOwner(owner int32) (bool, error) {
	if object, err := c.source.RecordObject(int(owner)); err == nil {
		old := c.source.tree.nodes[object]
		if old.controller == nil {
			return false, nil
		}
		target, err := c.target.RecordObject(int(owner))
		if err != nil {
			return true, err
		}
		fresh, err := c.directController(old.controller)
		if err != nil {
			return true, err
		}
		return true, setCurrentAVController(c.target.tree.nodes[target], fresh)
	}
	for old, record := range c.propertyRecords {
		if record != owner || old.controller == nil {
			continue
		}
		target := c.properties[old]
		if target == nil {
			return true, errors.New("native controller owner property is not constructed")
		}
		fresh, err := c.directController(old.controller)
		if err != nil {
			return true, err
		}
		return true, setCurrentPropertyController(target, fresh)
	}
	return false, nil
}
