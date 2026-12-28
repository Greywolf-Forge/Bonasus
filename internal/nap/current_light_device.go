// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/pc24"
)

type CurrentLightProgram struct {
	Observed        bool
	ReplaceWithBase bool
	LightMode       uint8
	MaterialSource  uint8
}

type CurrentDeviceLight struct {
	Identity                   EffectIdentity
	Slot                       uint32
	Revision                   uint32
	Kind                       DynamicEffectKind
	Direction                  NIFVec3
	Ambient, Diffuse, Specular NIFVec3
}

type CurrentLightOperationKind uint8

const (
	CurrentLightSet CurrentLightOperationKind = iota + 1
	CurrentLightEnable
	CurrentLightRenderState
)

type CurrentLightOperation struct {
	Kind    CurrentLightOperationKind
	Light   CurrentDeviceLight
	Slot    uint32
	Enabled bool
	State   uint32
	Value   uint32
}

type CurrentLightSelection struct {
	Lighting, UsesLights, CacheHit bool
	GlobalAmbient                  uint32
	AmbientSource, DiffuseSource   uint32
	EmissiveSource                 uint32
	Lights                         []CurrentDeviceLight
	Operations                     []CurrentLightOperation
}

type currentDeviceLight struct {
	value  CurrentDeviceLight
	active bool
}

type CurrentLightDevice struct {
	sourceBound                  bool
	projectionProof              *currentDirectionalFrameProof
	constructed                  bool
	issuer                       *EffectIssuer
	lights                       map[EffectIdentity]*currentDeviceLight
	active                       []EffectIdentity
	occupied                     [32]uint32
	nextSlot                     uint32
	cacheValid                   bool
	lastState                    CurrentEffectStateIdentity
	lastUsesLights, usesLights   bool
	lighting                     bool
	globalAmbient                uint32
	materialSource               uint8
	ambientSource, diffuseSource uint32
	emissiveSource               uint32
}

func NewCurrentLightDevice() *CurrentLightDevice {
	return &CurrentLightDevice{constructed: true, lights: make(map[EffectIdentity]*currentDeviceLight)}
}

func (d *CurrentLightDevice) valid() error {
	if d == nil || !d.constructed {
		return errors.New("CURRENT light device requires its actual constructor")
	}
	return nil
}

func (d *CurrentLightDevice) selection(ops []CurrentLightOperation, hit bool) CurrentLightSelection {
	out := CurrentLightSelection{
		Lighting: d.lighting, UsesLights: d.usesLights, CacheHit: hit,
		GlobalAmbient: d.globalAmbient, AmbientSource: d.ambientSource,
		DiffuseSource: d.diffuseSource, EmissiveSource: d.emissiveSource,
		Operations: ops,
	}
	for _, id := range d.active {
		out.Lights = append(out.Lights, d.lights[id].value)
	}
	return out
}

func (d *CurrentLightDevice) BeginScene() ([]CurrentLightOperation, error) {
	if err := d.valid(); err != nil {
		return nil, err
	}
	var ops []CurrentLightOperation
	for _, id := range d.active {
		light := d.lights[id]
		ops = append(ops, CurrentLightOperation{Kind: CurrentLightEnable, Slot: light.value.Slot})
		light.active = false
	}
	d.active = nil
	d.cacheValid = false
	return ops, nil
}

func (d *CurrentLightDevice) setRenderState(ops *[]CurrentLightOperation, state, value uint32) {
	var old uint32
	switch state {
	case 137:
		if d.lighting {
			old = 1
		}
		d.lighting = value != 0
	case 139:
		old, d.globalAmbient = d.globalAmbient, value
	case 145:
		old, d.diffuseSource = d.diffuseSource, value
	case 147:
		old, d.ambientSource = d.ambientSource, value
	case 148:
		old, d.emissiveSource = d.emissiveSource, value
	default:
		panic("unbound CURRENT light render state")
	}
	if old != value {
		*ops = append(*ops, CurrentLightOperation{Kind: CurrentLightRenderState, State: state, Value: value})
	}
}

func currentDeviceCandidate(light CurrentBoundLight) bool {
	return light.State.Value.Enabled && light.State.Value.Dimmer >= math.Float32frombits(0x3c23d70a)
}

func (d *CurrentLightDevice) validateBinding(state CurrentEffectStateIdentity, lights []CurrentBoundLight) error {
	if state.IsNull() && len(lights) != 0 {
		return errors.New("CURRENT NULL effect state has a nonempty light list")
	}
	owner := d.issuer
	for index, light := range lights {
		if light.Identity.issuer == nil || light.Identity.index <= 1 {
			return errors.New("CURRENT device light lacks its physical construction identity")
		}
		if owner == nil {
			owner = light.Identity.issuer
		}
		if light.Identity.issuer != owner {
			return errors.New("CURRENT device binding mixes process owners")
		}
		if index > 0 && lights[index-1].Identity.index >= light.Identity.index {
			return errors.New("CURRENT device binding is not in strict signed B0 order")
		}
		switch light.Kind {
		case DynamicAmbientLight, DynamicDirectionalLight, DynamicPointLight, DynamicSpotLight:
		default:
			return errors.New("CURRENT device binding contains a non-light effect")
		}
		if !finite32(light.State.Value.Dimmer) {
			return unsupportedCurrent("CURRENT nonfinite light predicate requires its unordered x87 branch")
		}
		if !currentDeviceCandidate(light) {
			continue
		}
		if light.Kind != DynamicDirectionalLight {
			return unsupportedCurrent("CURRENT active %s requires its device descriptor/ambient program", light.Kind)
		}
		if !validCurrentLight(&light.State.Value) ||
			!finite32(light.State.Direction.X) || !finite32(light.State.Direction.Y) || !finite32(light.State.Direction.Z) {
			return unsupportedCurrent("CURRENT nonfinite Directional descriptor requires its native numeric profile")
		}
		if prior := d.lights[light.Identity]; prior == nil && light.State.Revision == 0 {
			return unsupportedCurrent("CURRENT fresh B8=0 descriptor has unobserved native heap contents")
		}
		if _, err := makeCurrentDeviceLight(light, 0); err != nil {
			return err
		}
	}
	return nil
}

func currentLightProduct(intensity float32, rgb NIFVec3) (NIFVec3, error) {
	dimmer := float64(intensity)
	out := NIFVec3{
		float32(pc24.Mul(float64(rgb.X), dimmer)),
		float32(pc24.Mul(float64(rgb.Y), dimmer)),
		float32(pc24.Mul(float64(rgb.Z), dimmer)),
	}
	if !finite32(out.X) || !finite32(out.Y) || !finite32(out.Z) {
		return NIFVec3{}, unsupportedCurrent("CURRENT Directional Dimmer product is nonfinite")
	}
	return out, nil
}

func makeCurrentDeviceLight(light CurrentBoundLight, slot uint32) (CurrentDeviceLight, error) {
	value := CurrentDeviceLight{
		Identity: light.Identity, Slot: slot, Revision: light.State.Revision,
		Kind: light.Kind, Direction: light.State.Direction,
	}
	var err error
	if value.Ambient, err = currentLightProduct(light.State.Value.Dimmer, light.State.Value.Ambient); err != nil {
		return value, err
	}
	if value.Diffuse, err = currentLightProduct(light.State.Value.Dimmer, light.State.Value.Diffuse); err != nil {
		return value, err
	}
	value.Specular, err = currentLightProduct(light.State.Value.Dimmer, light.State.Value.Specular)
	return value, err
}

func (d *CurrentLightDevice) allocateSlot() (uint32, error) {
	for visited := 0; visited <= 1024; visited++ {
		slot := d.nextSlot
		bit := uint32(1) << (slot & 31)
		free := d.occupied[slot>>5]&bit == 0
		if free {
			d.occupied[slot>>5] |= bit
		}
		d.nextSlot = (slot + 1) & 1023
		if free {
			return slot, nil
		}
	}
	return 0, unsupportedCurrent("no logical light indices remain")
}

func (d *CurrentLightDevice) Bind(state CurrentEffectStateIdentity, lights []CurrentBoundLight, program CurrentLightProgram) (CurrentLightSelection, error) {
	return d.bindWithReader(program, func() (CurrentEffectStateIdentity, []CurrentBoundLight, error) {
		return state, lights, nil
	})
}

func (d *CurrentLightDevice) bindWithReader(program CurrentLightProgram, read func() (CurrentEffectStateIdentity, []CurrentBoundLight, error)) (CurrentLightSelection, error) {
	if err := d.valid(); err != nil {
		return CurrentLightSelection{}, err
	}
	if d.projectionProof != nil {
		return d.selection(nil, false), unsupportedCurrent("CURRENT source Bind cannot mix with projection-only frame history")
	}
	if !program.Observed {
		return d.selection(nil, false), unsupportedCurrent("CURRENT device program has no reached source observation")
	}
	var ops []CurrentLightOperation
	if program.ReplaceWithBase {
		d.sourceBound = true
		d.setRenderState(&ops, 137, 0)
		return d.selection(ops, false), nil
	}
	if program.LightMode > 7 || program.MaterialSource > 7 {
		return d.selection(nil, false), errors.New("CURRENT light program exceeds its source 3-bit fields")
	}
	if program.LightMode == 0 && program.MaterialSource != 0 && program.MaterialSource != 2 {
		d.sourceBound = true
		d.setRenderState(&ops, 137, 0)
		return d.selection(ops, false), nil
	}
	if read == nil {
		return d.selection(nil, false), errors.New("CURRENT device binding has no reached effect-state/list reader")
	}
	state, lights, err := read()
	if err != nil {
		return d.selection(nil, false), err
	}
	if err := d.validateBinding(state, lights); err != nil {
		return d.selection(nil, false), err
	}
	d.sourceBound = true
	if d.issuer == nil && len(lights) != 0 {
		d.issuer = lights[0].Identity.issuer
	}
	if program.LightMode == 0 {
		d.usesLights = false
		if d.materialSource == 1 {
			d.setRenderState(&ops, 148, 0)
			d.setRenderState(&ops, 147, 0)
			d.setRenderState(&ops, 145, 0)
			d.materialSource = 0
		}
	} else {
		if d.materialSource != program.MaterialSource {
			switch program.MaterialSource {
			case 0, 1:
				d.setRenderState(&ops, 148, uint32(program.MaterialSource))
				d.setRenderState(&ops, 147, 0)
				d.setRenderState(&ops, 145, 0)
			case 2:
				d.setRenderState(&ops, 148, 0)
				d.setRenderState(&ops, 147, 1)
				d.setRenderState(&ops, 145, 1)
			}

			d.materialSource = program.MaterialSource
		}
		d.usesLights = true
	}
	d.setRenderState(&ops, 137, 1)
	if d.cacheValid && state == d.lastState && d.usesLights == d.lastUsesLights {
		return d.selection(ops, true), nil
	}
	eligible := make(map[EffectIdentity]bool, len(lights))
	for _, light := range lights {
		if currentDeviceCandidate(light) {
			eligible[light.Identity] = true
		}
	}
	retained := d.active[:0]
	for _, id := range d.active {
		prior := d.lights[id]
		if eligible[id] {
			retained = append(retained, id)
			continue
		}
		ops = append(ops, CurrentLightOperation{Kind: CurrentLightEnable, Slot: prior.value.Slot})
		prior.active = false
	}
	d.active = retained
	visits := len(d.active)
	if d.usesLights {
		for _, light := range lights {
			if visits >= 8 {
				break
			}
			if !currentDeviceCandidate(light) {
				continue
			}
			prior := d.lights[light.Identity]
			if prior == nil {
				slot, err := d.allocateSlot()
				if err != nil {
					return d.selection(ops, false), err
				}
				value, err := makeCurrentDeviceLight(light, slot)
				if err != nil {
					return d.selection(ops, false), err
				}
				prior = &currentDeviceLight{value: value}
				d.lights[light.Identity] = prior
				ops = append(ops, CurrentLightOperation{Kind: CurrentLightSet, Slot: slot, Light: value})
			} else if prior.value.Revision != light.State.Revision {
				value, err := makeCurrentDeviceLight(light, prior.value.Slot)
				if err != nil {
					return d.selection(ops, false), err
				}
				prior.value = value
				ops = append(ops, CurrentLightOperation{Kind: CurrentLightSet, Slot: value.Slot, Light: value})
			}
			if !prior.active {
				ops = append(ops, CurrentLightOperation{Kind: CurrentLightEnable, Slot: prior.value.Slot, Enabled: true})
				prior.active = true
				d.active = slices.Insert(d.active, 0, light.Identity)
			}
			visits++
		}
	}

	d.setRenderState(&ops, 139, 0xff000000)
	d.lastState, d.lastUsesLights, d.cacheValid = state, d.usesLights, true
	return d.selection(ops, false), nil
}

func (d *CurrentLightDevice) Release(id EffectIdentity) ([]CurrentLightOperation, error) {
	if err := d.valid(); err != nil {
		return nil, err
	}
	if d.projectionProof != nil {
		return nil, unsupportedCurrent("CURRENT source Release cannot mix with projection-only frame history")
	}
	if id.issuer == nil || id.index <= 1 || d.issuer != nil && d.issuer != id.issuer {
		return nil, errors.New("invalid CURRENT device retirement identity")
	}
	prior := d.lights[id]
	if prior == nil {
		return nil, nil
	}
	slot := prior.value.Slot
	ops := []CurrentLightOperation{{Kind: CurrentLightEnable, Slot: slot}}
	if at := slices.Index(d.active, id); at >= 0 {
		d.active = slices.Delete(d.active, at, at+1)
	}
	delete(d.lights, id)
	d.occupied[slot>>5] &^= uint32(1) << (slot & 31)

	return ops, nil
}
