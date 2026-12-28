// SPDX-License-Identifier: MIT

package nap

import "fmt"

type NIFParticleDrag struct {
	Object                     int32
	Axis                       NIFVec3
	Percentage, Range, Falloff float32
}

type NIFParticleSpawn struct {
	Generations, Minimum, Maximum                  uint16
	Percentage, SpeedVariation, DirectionVariation float32
	Lifespan, LifespanVariation                    float32
	SpeedAddition                                  *float32
}

type NIFLegacyParticle struct {
	Next, Controller, ColorData int32
	GrowFade                    *NIFLegacyParticleGrowFade
	Rotation                    *NIFLegacyParticleRotation
	Gravity                     *NIFLegacyParticleGravity
	Bomb                        *NIFLegacyParticleBomb
	Collider                    *NIFLegacyParticleCollider
	System                      *NIFLegacyParticleSystem
}

type NIFLegacyParticleGrowFade struct{ Grow, Fade float32 }
type NIFLegacyParticleRotation struct {
	RandomAxis uint8
	Axis       NIFVec3
	Speed      float32
}
type NIFLegacyParticleGravity struct {
	Decay, Force        float32
	Type                uint32
	Position, Direction NIFVec3
}
type NIFLegacyParticleBomb struct {
	Decay, Duration, DeltaV, Start float32
	DecayType                      uint32
	Symmetry                       *uint32
	Position, Direction            NIFVec3
}
type NIFLegacyParticleCollider struct {
	Bounce                       float32
	HasCollisionFlags            bool
	SpawnOnCollide, DieOnCollide uint8
	Height, Width, Radius        float32
	Position, XAxis, YAxis       NIFVec3
	Plane                        NIFVec4
}
type NIFLegacyParticleSystem struct {
	Speed, SpeedVariation, Declination, DeclinationVariation float32
	PlanarAngle, PlanarAngleVariation                        float32
	InitialNormal                                            NIFVec3
	InitialColor                                             NIFVec4
	InitialSize, EmitStart, EmitStop                         float32
	Reset                                                    uint8
	BirthRate, Lifetime, LifetimeVariation                   float32
	UseBirthRate, SpawnOnDeath                               uint8
	EmitterDimensions                                        NIFVec3
	Emitter                                                  int32
	SpawnGenerations                                         uint16
	PercentageSpawned                                        float32
	SpawnMultiplier                                          uint16
	SpawnSpeedChaos, SpawnDirectionChaos                     float32
	NumParticles, NumValid                                   uint16
	Particles                                                []NIFParticleDescription
	RotationAxes                                             []NIFVec3
	EmitterModifier, ParticleModifier, ParticleCollider      int32
	StaticTargetBound                                        uint8
}

type particleFields struct {
	r   *nifRecordReader
	err error
}

func (f *particleFields) float() (v float32) {
	if f.err == nil {
		v, f.err = readNIFFloat32(f.r.cursor)
	}
	return
}
func (f *particleFields) byte() (v uint8) {
	if f.err == nil {
		v, f.err = f.r.cursor.u8()
	}
	return
}
func (f *particleFields) short() (v uint16) {
	if f.err == nil {
		v, f.err = f.r.cursor.u16()
	}
	return
}
func (f *particleFields) word() (v uint32) {
	if f.err == nil {
		v, f.err = f.r.cursor.u32()
	}
	return
}
func (f *particleFields) vec3() (v NIFVec3) {
	if f.err == nil {
		v, f.err = readNIFVec3(f.r.cursor)
	}
	return
}
func (f *particleFields) vec4() (v NIFVec4) {
	if f.err == nil {
		v, f.err = readNIFVec4(f.r.cursor)
	}
	return
}
func (f *particleFields) ref(role string) (v int32) {
	v = -1
	if f.err == nil {
		v, f.err = f.r.referenceValue(role)
	}
	return
}

func (r *nifRecordReader) readParticleCoverageRecord(kind string) (bool, error) {
	switch kind {
	case "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleMeshes":
		return true, r.readNiTriShape()
	case "NiParticleSystem", "NiMeshParticleSystem":
		return true, r.readNiParticleSystem()
	case "NiParticleMeshesData":
		return true, r.readLegacyParticleMeshesData()
	case "NiParticlesData", "NiAutoNormalParticlesData", "NiRotatingParticlesData":
		return true, r.readOldParticlesData(kind)
	case "NiPSysData", "NiMeshPSysData":
		return true, r.readNiPSysData(kind)
	case "NiPSysDragModifier":
		return true, r.readNiPSysDragModifier()
	case "NiPSysMeshUpdateModifier":
		return true, r.readNiPSysMeshUpdateModifier()
	case "NiPSysEmitterCtlr", "NiPSysEmitterCtlrData", "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr",
		"NiPSysModifierActiveCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr",
		"NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysEmitterInitialRadiusCtlr",
		"NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysInitialRotSpeedCtlr",
		"NiPSysInitialRotSpeedVarCtlr", "NiPSysInitialRotAngleCtlr", "NiPSysInitialRotAngleVarCtlr":
		return true, r.readAnimationRecord(kind)
	case "NiParticleSystemController":
		return true, r.readLegacyParticleSystem()
	case "NiParticleGrowFade", "NiParticleColorModifier", "NiParticleRotation", "NiGravity", "NiParticleBomb", "NiSphericalCollider", "NiPlanarCollider":
		return true, r.readLegacyParticleModifier(kind)
	}
	return false, nil
}

func (r *nifRecordReader) readNiPSysDragModifier() error {
	if err := r.readNiPSysModifier(); err != nil {
		return err
	}
	f := particleFields{r: r}
	v := NIFParticleDrag{Object: f.ref("drag-object"), Axis: f.vec3(), Percentage: f.float(), Range: f.float(), Falloff: f.float()}
	if f.err != nil {
		return f.err
	}
	r.modifier.Drag = &v
	return nil
}

func (r *nifRecordReader) readNiPSysMeshUpdateModifier() error {
	if err := r.readNiPSysModifier(); err != nil {
		return err
	}
	first := len(r.references)
	if err := r.readRefList32("particle-update-mesh"); err != nil {
		return err
	}
	r.modifier.Meshes = make([]int32, len(r.references)-first)
	for i, ref := range r.references[first:] {
		r.modifier.Meshes[i] = ref.Value
	}
	return nil
}

func (r *nifRecordReader) readLegacyParticleModifier(kind string) error {
	if r.version < 0x04000002 {
		return fmt.Errorf("legacy particle modifier before 4.0.0.2: %#x", r.version)
	}
	f := particleFields{r: r}
	v := NIFLegacyParticle{Next: f.ref("next-particle-modifier"), Controller: f.ref("particle-controller"), ColorData: -1}
	switch kind {
	case "NiParticleGrowFade":
		v.GrowFade = &NIFLegacyParticleGrowFade{Grow: f.float(), Fade: f.float()}
	case "NiParticleColorModifier":
		v.ColorData = f.ref("particle-color-data")
	case "NiParticleRotation":
		v.Rotation = &NIFLegacyParticleRotation{RandomAxis: f.byte(), Axis: f.vec3(), Speed: f.float()}
	case "NiGravity":
		v.Gravity = &NIFLegacyParticleGravity{Decay: f.float(), Force: f.float(), Type: f.word(), Position: f.vec3(), Direction: f.vec3()}
	case "NiParticleBomb":
		b := NIFLegacyParticleBomb{Decay: f.float(), Duration: f.float(), DeltaV: f.float(), Start: f.float(), DecayType: f.word()}
		if r.version >= 0x0401000c {
			s := f.word()
			b.Symmetry = &s
		}
		b.Position, b.Direction = f.vec3(), f.vec3()
		v.Bomb = &b
	case "NiSphericalCollider", "NiPlanarCollider":
		c := NIFLegacyParticleCollider{Bounce: f.float(), HasCollisionFlags: r.version >= 0x04020002}
		if c.HasCollisionFlags {
			c.SpawnOnCollide, c.DieOnCollide = f.byte(), f.byte()
		}
		if kind == "NiPlanarCollider" {
			c.Height, c.Width = f.float(), f.float()
			c.Position, c.XAxis, c.YAxis = f.vec3(), f.vec3(), f.vec3()
			c.Plane = f.vec4()
		} else {
			c.Radius, c.Position = f.float(), f.vec3()
		}
		v.Collider = &c
	}
	if f.err != nil {
		return f.err
	}
	r.legacyParticle = &v
	return nil
}

func (r *nifRecordReader) readLegacyParticleSystem() error {
	if r.version < 0x04000002 {
		return fmt.Errorf("legacy particle system before 4.0.0.2: %#x", r.version)
	}
	if err := r.readTrackedClock(); err != nil {
		return err
	}
	f := particleFields{r: r}
	v := NIFLegacyParticleSystem{
		Speed: f.float(), SpeedVariation: f.float(), Declination: f.float(), DeclinationVariation: f.float(),
		PlanarAngle: f.float(), PlanarAngleVariation: f.float(), InitialNormal: f.vec3(), InitialColor: f.vec4(),
		InitialSize: f.float(), EmitStart: f.float(), EmitStop: f.float(), Reset: f.byte(), BirthRate: f.float(),
		Lifetime: f.float(), LifetimeVariation: f.float(), UseBirthRate: f.byte(), SpawnOnDeath: f.byte(),
		EmitterDimensions: f.vec3(), Emitter: f.ref("legacy-particle-emitter"), SpawnGenerations: f.short(),
		PercentageSpawned: f.float(), SpawnMultiplier: f.short(), SpawnSpeedChaos: f.float(), SpawnDirectionChaos: f.float(),
		NumParticles: f.short(), NumValid: f.short(),
	}
	if f.err != nil {
		return f.err
	}
	if v.NumValid > v.NumParticles {
		return fmt.Errorf("%d valid particles exceed capacity %d", v.NumValid, v.NumParticles)
	}
	v.Particles, v.RotationAxes, f.err = particleDescriptions(r.cursor, int(v.NumParticles), true)
	v.EmitterModifier = f.ref("legacy-emitter-modifier")
	v.ParticleModifier = f.ref("legacy-particle-modifier")
	v.ParticleCollider = f.ref("legacy-particle-collider")
	v.StaticTargetBound = f.byte()
	if f.err != nil {
		return f.err
	}
	r.legacyParticle = &NIFLegacyParticle{Next: -1, Controller: -1, ColorData: -1, System: &v}
	return nil
}
