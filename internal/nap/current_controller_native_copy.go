// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type currentNativeControllerReceiver interface {
	registerController(source, copied *currentTimeController) error
	controllerTarget(source *plotCurrentAV) (*plotCurrentAV, error)
	directController(source *currentTimeController) (*currentTimeController, error)
	controllerInput(source *currentTransformInterpolator) (*currentTransformInterpolator, error)
}

func createNativeCurrentTransformController(source *currentTimeController, receiver currentNativeControllerReceiver) (*currentTimeController, error) {
	return createNativeCurrentController(source, receiver)
}

type currentNativeSingleBlendReceiver interface {
	controllerBlend(source *currentBlend) (*currentBlend, error)
}

type currentNativeEmitterBlendReceiver interface {
	directControllerBlend(source *currentBlend) (*currentBlend, error)
}

type currentNativePoint3ControllerReceiver interface {
	point3Input(source *currentPoint3Interpolator) (*currentPoint3Interpolator, error)
}

type currentNativeScalarControllerReceiver interface {
	controllerScalar(source *currentScalarInterpolator, direct bool) (*currentScalarInterpolator, error)
	controllerPropertyTarget(source *currentPropertyLifetime) (*currentPropertyLifetime, error)
}

type currentNativeManagerReceiver interface {
	copyManager(source, copied *currentActorManager) error
}

type currentNativeLegacyParticleReceiver interface {
	createLegacyParticleController(source *currentTimeController, host currentHostControllerInitialization) (*currentTimeController, error)
}

func createNativeCurrentController(source *currentTimeController, receiver currentNativeControllerReceiver) (*currentTimeController, error) {
	return createNativeCurrentControllerWithHostInitialization(source, receiver, currentHostControllerInitialization{})
}

func createNativeCurrentControllerWithHostInitialization(source *currentTimeController, receiver currentNativeControllerReceiver, host currentHostControllerInitialization) (*currentTimeController, error) {
	if source == nil || source.life.terminal || source.life.snapshot || receiver == nil {
		return nil, unsupportedCurrent("native controller copy lacks a live source/receiver")
	}
	if source.legacyParticle != nil || source.life.kind == "NiParticleSystemController" {
		old, ok := receiver.(currentNativeLegacyParticleReceiver)
		if !ok {
			return nil, unsupportedCurrent("legacy particle controller copy requires a clone target")
		}
		return old.createLegacyParticleController(source, host)
	}
	if source.legacyVisLinkStarted && !source.linked {
		return nil, unsupportedCurrent("native Vis Copy cannot consume an interrupted allocating Link")
	}
	if source.life.kind == "NiGeomMorpherController" || source.morph != nil {
		if m := source.morph; m == nil || !source.loaded || !source.linked || !m.linked || m.dataPending || m.arrayDestroying {
			return nil, unsupportedCurrent("native Morph Copy requires its completely linked source")
		}
	}
	c, err := newCurrentTimeController(source.life.kind)
	if err != nil {
		return nil, err
	}
	if c.floatExtra != nil {
		names, ok := receiver.(currentNativeNameReceiver)
		if !ok {
			return c, unsupportedCurrent("native FloatExtra constructor has no process provenance")
		}
		c.floatExtra.nameOwner = currentNameOwner{manager: names.currentNameProcess().currentNames()}
	}
	host.applyFresh(c)
	c.kfSingle = source.kfSingle
	if err := copyNativeCurrentTimeController(source, c, receiver); err != nil {
		return c, err
	}
	if source.boneLOD != nil {
		if !source.loaded || !source.linked || !source.boneLOD.postDone || source.boneLOD.clearPhase != 0 {
			return c, unsupportedCurrent("native BoneLOD Copy requires a completely linked source")
		}
		if err := source.boneLOD.state.copyNativeHeader(c.boneLOD.state); err != nil {
			return c, err
		}
		c.loaded, c.linked = true, true
		return c, nil
	}
	if source.legacyLookAt != nil {
		if c.legacyLookAt == nil {
			return c, unsupportedCurrent("native legacy LookAt lost its typed constructor")
		}
		old, next := source.legacyLookAt, c.legacyLookAt
		next.flags, next.aim = old.flags, old.aim
		next.source, next.bound = old.source, old.bound
		c.loaded, c.linked = source.loaded, source.linked
		return c, nil
	}
	if source.legacyPath != nil {
		if !source.loaded || !source.linked || c.legacyPath == nil {
			return c, unsupportedCurrent("native PathController Copy requires its completely linked source")
		}
		if err := copyPathSuffix(source.legacyPath, c.legacyPath); err != nil {
			return c, err
		}
		c.legacyPath.loaded = source.legacyPath.loaded
		c.loaded, c.linked = true, true
		return c, nil
	}
	if source.morph != nil {
		if err := copyNativeMorph(source, c, receiver); err != nil {
			return c, err
		}
		c.loaded, c.linked = true, true
		return c, nil
	}
	if source.life.kind == "NiUVController" {
		if err := c.copyNativeUV(source); err != nil {
			return c, err
		}
		c.loaded, c.linked = true, true
		return c, nil
	}
	if source.manager != nil {
		manager, ok := receiver.(currentNativeManagerReceiver)
		if !ok || c.manager == nil {
			return c, unsupportedCurrent("manager copy requires a compatible destination")
		}
		if err := manager.copyManager(source.manager, c.manager); err != nil {
			return c, err
		}
		c.loaded, c.linked = true, true
		return c, nil
	}
	if (source.life.kind == "NiMaterialColorController" || source.life.kind == "NiLightColorController") &&
		(source.input != nil || source.scalar != nil ||
			source.point3 != nil && source.singleBlend != nil ||
			source.singleBlend != nil && (source.singleBlend.life == nil || source.singleBlend.life.kind != "NiBlendPoint3Interpolator")) {

		if source.life.kind == "NiMaterialColorController" {
			return c, unsupportedCurrent("native MaterialColor Copy requires its physical Point3 input receiver")
		}
		return c, unsupportedCurrent("native LightColor Copy requires its physical Point3 input receiver")
	}
	if source.multi != nil {
		multi, ok := receiver.(currentNativeMultiReceiver)
		if !ok {
			return c, unsupportedCurrent("native Multi lacks its common embedded registration receiver")
		}
		if err := c.multi.construct(source.multi.count); err != nil {
			return c, err
		}
		c.multi.additional = source.multi.additional
		if len(source.multi.blends) != int(source.multi.count) {
			return c, unsupportedCurrent("native Multi Copy lost its source inline array")
		}
		for j, old := range source.multi.blends {
			if err := multi.copyEmbeddedBlend(old, c.multi.blends[j]); err != nil {
				return c, err
			}
		}
		c.loaded, c.linked = true, true
		return c, nil
	}
	if source.input != nil {
		input, err := receiver.controllerInput(source.input)
		if err != nil {
			return c, err
		}
		if err := setCurrentControllerInput(c, input); err != nil {
			return c, err
		}
	}
	if source.scalar != nil {
		extra, ok := receiver.(currentNativeScalarControllerReceiver)
		if !ok {
			return c, unsupportedCurrent("native scalar controller lacks its common input receiver")
		}
		input, err := extra.controllerScalar(source.scalar, false)
		if err != nil {
			return c, err
		}
		if err = setCurrentScalarInput(&c.scalar, input); err != nil {
			return c, err
		}
	}
	if source.point3 != nil {
		extra, ok := receiver.(currentNativePoint3ControllerReceiver)
		if !ok {
			return c, unsupportedCurrent("native Point3 controller lacks its common GetClone receiver")
		}
		input, err := extra.point3Input(source.point3)
		if err != nil {
			return c, err
		}
		if err = setCurrentPoint3Input(c, input); err != nil {
			return c, err
		}
	}
	if source.singleBlend != nil {
		extra, ok := receiver.(currentNativeSingleBlendReceiver)
		if !ok {
			return c, unsupportedCurrent("native Single Blend lacks its common GetClone receiver")
		}
		input, err := extra.controllerBlend(source.singleBlend)
		if err != nil {
			return c, err
		}
		if err = setCurrentSingleBlend(c, input); err != nil {
			return c, err
		}
	}
	if source.life.kind == "NiMaterialColorController" || source.life.kind == "NiLightColorController" {
		c.colorTarget = source.colorTarget
	}
	if c.flip != nil {
		if source.flip == nil {
			return c, unsupportedCurrent("native Flip Copy lacks its physical typed suffix")
		}
		if err := c.flip.copyFrom(source.flip); err != nil {
			return c, err
		}
	}
	if c.texture != nil {
		if source.texture == nil {
			return c, unsupportedCurrent("native Texture Copy lacks its physical typed suffix")
		}

		c.texture.value = source.texture.value
		c.texture.shader = source.texture.shader
		c.texture.slot = source.texture.slot
		c.texture.operation = source.texture.operation
	}
	if source.floatExtra != nil {

		if c.floatExtra == nil {
			return c, unsupportedCurrent("native FloatExtra Copy lost its typed suffix")
		}
		dst := &c.floatExtra.nameOwner
		if err := dst.manager.replace(dst, source.floatExtra.nameOwner.borrow(source.floatExtra.namePresent)); err != nil {
			return c, err
		}
		c.floatExtra.name, c.floatExtra.namePresent, err = dst.value()
		if err != nil {
			return c, err
		}
	}
	if isCurrentPhysicalNamedController(source.life.kind) {

		if err := c.setPhysicalNamedName(source.named.rawName); err != nil {
			return c, err
		}
	}
	if source.life.kind == "NiPSysEmitterCtlr" {
		if source.visibility != nil {
			extra, ok := receiver.(currentNativeScalarControllerReceiver)
			if !ok {
				return c, unsupportedCurrent("native Emitter Bool lacks direct CreateClone receiver")
			}
			input, err := extra.controllerScalar(source.visibility, true)
			if err != nil {
				return c, err
			}
			if err = setCurrentScalarInput(&c.visibility, input); err != nil {
				return c, err
			}
		}
		if source.visibilityBlend != nil {
			if source.visibility != nil {
				return c, unsupportedCurrent("native Emitter +40 has multiple inputs")
			}
			extra, ok := receiver.(currentNativeEmitterBlendReceiver)
			if !ok {
				return c, unsupportedCurrent("native Emitter Bool Blend lacks direct CreateClone receiver")
			}
			input, err := extra.directControllerBlend(source.visibilityBlend)
			if err != nil {
				return c, err
			}
			if err = setCurrentEmitterActiveInput(c, CurrentInterpolatorReference{blend: input}); err != nil {
				return c, err
			}
		}
		c.visibilityRecord = source.visibilityRecord
	}
	c.loaded, c.linked = true, true
	return c, nil
}

func copyNativeCurrentTimeController(source, c *currentTimeController, receiver currentNativeControllerReceiver) error {
	c.record = source.record
	if err := receiver.registerController(source, c); err != nil {
		return err
	}
	c.clock = source.clock
	if source.state != nil {
		*c.state = *source.state
	}
	c.state.scaled = -math.MaxFloat32
	if source.target != nil {
		target, err := receiver.controllerTarget(source.target)
		if err != nil {
			return fmt.Errorf("controller record=%d type=%q Target: %w", source.record, source.life.kind, err)
		}

		if target != nil && target.record != nil && source.target.record != nil && target.record.Type == source.target.record.Type {
			c.target = target
		}
	}
	if source.propertyTarget != nil {
		extra, ok := receiver.(currentNativeScalarControllerReceiver)
		if !ok {
			return unsupportedCurrent("native property Target lacks its common clone receiver")
		}
		target, err := extra.controllerPropertyTarget(source.propertyTarget)
		if err != nil {
			return err
		}
		if target != nil && target.kind == source.propertyTarget.kind {
			c.propertyTarget = target
		}
	}
	c.syncPhysicalTextureTarget()
	if source.next != nil {
		next, err := receiver.directController(source.next)
		if err != nil {
			return err
		}
		if err := setCurrentController(&c.next, next); err != nil {
			if c.legacyParticle != nil && next != nil && c.next == next {
				c.legacyParticle.nextRetainPending = true
			}
			return err
		}
	}
	return nil
}

func createNativeCurrentTransformInterpolator(source *currentTransformInterpolator, register func(*currentTransformInterpolator, *currentTransformInterpolator) error) (*currentTransformInterpolator, error) {
	if source == nil || source.life.terminal || source.life.snapshot || register == nil {
		return nil, unsupportedCurrent("native Transform input copy lacks live source/registration")
	}
	if source.path != nil {
		return nil, unsupportedCurrent("native NiPathInterpolator Copy/Process must use its typed receiver")
	}
	if source.compact != nil {
		return nil, unsupportedCurrent("native compact Transform requires the shared Basis clone context")
	}
	p := newCurrentTransformInterpolator()
	p.record = source.record
	if err := register(source, p); err != nil {
		return p, err
	}
	p.value = source.value
	p.value.Pose = source.retainedTransformPose()
	if err := setCurrentTransformData(p, source.data); err != nil {
		return p, err
	}
	p.keys = source.retainedTransformKeys()
	p.copyTransformSampler(source)
	p.loaded = true
	return p, nil
}

func finishRawCurrentController(c *currentTimeController) error {
	if c == nil {
		return nil
	}
	if !c.life.terminal {
		if c.life.references != 0 {
			return errors.New("native controller raw unwind reached an owned allocation")
		}
		c.life.terminal = true
	}
	return c.release()
}
func finishRawCurrentInterpolator(p *currentTransformInterpolator) error {
	if p == nil {
		return nil
	}
	if !p.life.terminal {
		if p.life.references != 0 {
			return errors.New("native input raw unwind reached an owned allocation")
		}
		p.life.terminal = true
	}
	return p.release()
}
