// SPDX-License-Identifier: MIT

package nap

import "fmt"

func (reader *nifRecordReader) readNiParticleSystem() error {

	if err := reader.readNiTriShape(); err != nil {
		return err
	}
	if reader.version < 0x0a010000 {
		return nil
	}
	world, err := reader.readBool("particle-system world-space")
	if err != nil {
		return err
	}
	reader.particleWorldSpace = &world
	return reader.readRefList32("particle-modifier")
}

type NIFParticleModifier struct {
	Order         uint32
	System        int32
	Active        bool
	Grow          *NIFParticleGrowFade
	SpawnOnDeath  bool
	BoundSkip     uint16
	Rotation      *NIFParticleRotation
	Gravity       *NIFParticleGravity
	Volume        *NIFVolumeEmitter
	Mesh          *NIFMeshEmitter   `json:",omitempty"`
	FirstCollider *int32            `json:",omitempty"`
	Drag          *NIFParticleDrag  `json:",omitempty"`
	Spawn         *NIFParticleSpawn `json:",omitempty"`
	Meshes        []int32           `json:",omitempty"`
}

func (reader *nifRecordReader) readNiPSysModifier() error {
	name, err := reader.cursor.sizedString()
	if err != nil {
		return fmt.Errorf("particle modifier name: %w", err)
	}
	reader.name = name
	var m NIFParticleModifier
	if m.Order, err = reader.cursor.u32(); err != nil {
		return err
	}
	if m.System, err = reader.referenceValue("particle-modifier-target"); err != nil {
		return err
	}

	active, err := reader.cursor.u8()
	if err != nil {
		return fmt.Errorf("particle modifier active: %w", err)
	}
	m.Active = active != 0
	reader.modifier = &m
	return nil
}

func (reader *nifRecordReader) readNiPSysAgeDeathModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}

	flag, err := reader.cursor.u8()
	if err != nil {
		return fmt.Errorf("spawn on death: %w", err)
	}
	reader.modifier.SpawnOnDeath = flag != 0
	return reader.readRef("spawn-modifier")
}

func (reader *nifRecordReader) readNiPSysBoundUpdateModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}
	var err error
	reader.modifier.BoundSkip, err = reader.cursor.u16()
	return err
}

func (reader *nifRecordReader) readNiPSysColorModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}
	return reader.readRef("color-data")
}

type NIFParticleRotation struct {
	InitialSpeed, SpeedVariation, InitialAngle, AngleVariation float32
	RandomSpeedSign, RandomAxis                                bool
	Axis                                                       NIFVec3
}

func (reader *nifRecordReader) readNiPSysRotationModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}
	var v NIFParticleRotation
	var err error
	if v.InitialSpeed, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if reader.version == 0x14000004 {
		for _, dest := range []*float32{&v.SpeedVariation, &v.InitialAngle, &v.AngleVariation} {
			if *dest, err = readNIFFloat32(reader.cursor); err != nil {
				return err
			}
		}
		if v.RandomSpeedSign, err = reader.readBool("rotation random speed sign"); err != nil {
			return err
		}
	}
	if v.RandomAxis, err = reader.readBool("rotation random axis"); err != nil {
		return err
	}
	if v.Axis, err = readNIFVec3(reader.cursor); err != nil {
		return err
	}
	reader.modifier.Rotation = &v
	return nil
}

func (reader *nifRecordReader) readNamedParticleController() error {
	if reader.version != 0x14000004 {
		return fmt.Errorf("unsupported named particle controller version %#x", reader.version)
	}
	if err := reader.readTrackedController(); err != nil {
		return err
	}
	name, err := reader.cursor.sizedString()
	if err == nil {
		reader.name = name
	}
	return err
}

type NIFParticleGravity struct {
	Object                      int32
	Axis                        NIFVec3
	Decay, Strength             float32
	ForceType                   uint32
	Turbulence, TurbulenceScale float32
}

func (reader *nifRecordReader) readNiPSysGravityModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}
	if err := reader.readRef("gravity-object"); err != nil {
		return err
	}
	g := NIFParticleGravity{Object: reader.references[len(reader.references)-1].Value}
	var err error
	if g.Axis, err = readNIFVec3(reader.cursor); err != nil {
		return err
	}
	if g.Decay, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if g.Strength, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if g.ForceType, err = reader.cursor.u32(); err != nil {
		return err
	}
	if g.Turbulence, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if g.TurbulenceScale, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	reader.modifier.Gravity = &g
	return nil
}

type NIFParticleGrowFade struct {
	GrowTime, FadeTime             float32
	GrowGeneration, FadeGeneration uint16
}

func (reader *nifRecordReader) readNiPSysGrowFadeModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}
	var v NIFParticleGrowFade
	var e error
	if v.GrowTime, e = readNIFFloat32(reader.cursor); e != nil {
		return e
	}
	if v.GrowGeneration, e = reader.cursor.u16(); e != nil {
		return e
	}
	if v.FadeTime, e = readNIFFloat32(reader.cursor); e != nil {
		return e
	}
	if v.FadeGeneration, e = reader.cursor.u16(); e != nil {
		return e
	}
	reader.modifier.Grow = &v
	return nil
}

func (reader *nifRecordReader) readNiPSysSpawnModifier() error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}
	var v NIFParticleSpawn
	var err error
	if v.Generations, err = reader.cursor.u16(); err != nil {
		return err
	}
	if v.Percentage, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if v.Minimum, err = reader.cursor.u16(); err != nil {
		return err
	}
	if v.Maximum, err = reader.cursor.u16(); err != nil {
		return err
	}
	for _, dst := range []*float32{&v.SpeedVariation, &v.DirectionVariation, &v.Lifespan, &v.LifespanVariation} {
		if *dst, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	if reader.version >= 0x0a020001 && reader.version <= 0x0a040001 {
		var value float32
		if value, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
		v.SpeedAddition = &value
	}
	reader.modifier.Spawn = &v
	return nil
}

type NIFEmitterParameters struct {
	Speed, SpeedVariation             float32
	Declination, DeclinationVariation float32
	PlanarAngle, PlanarAngleVariation float32
	InitialColor                      NIFVec4
	InitialRadius, RadiusVariation    float32
	Lifespan, LifespanVariation       float32
}

type NIFVolumeEmitter struct {
	NIFEmitterParameters
	Object     int32
	Dimensions NIFVec3
}

func (reader *nifRecordReader) readNiPSysEmitter(v *NIFEmitterParameters) error {
	if err := reader.readNiPSysModifier(); err != nil {
		return err
	}

	var err error
	for _, dst := range []*float32{&v.Speed, &v.SpeedVariation, &v.Declination, &v.DeclinationVariation, &v.PlanarAngle, &v.PlanarAngleVariation} {
		if *dst, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	if v.InitialColor, err = readNIFVec4(reader.cursor); err != nil {
		return err
	}
	if v.InitialRadius, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if reader.version >= 0x0a040001 {
		if v.RadiusVariation, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	for _, dst := range []*float32{&v.Lifespan, &v.LifespanVariation} {
		if *dst, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	return nil
}

func (reader *nifRecordReader) readNiPSysVolumeEmitter(kind string) error {
	v := NIFVolumeEmitter{Object: -1}
	if err := reader.readNiPSysEmitter(&v.NIFEmitterParameters); err != nil {
		return err
	}
	var err error
	if reader.version >= 0x0a010000 {
		if v.Object, err = reader.referenceValue("emitter-object"); err != nil {
			return err
		}
	}
	if v.Dimensions.X, err = readNIFFloat32(reader.cursor); err != nil {
		return err
	}
	if kind != "NiPSysSphereEmitter" {
		if v.Dimensions.Y, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	if kind == "NiPSysBoxEmitter" {
		if v.Dimensions.Z, err = readNIFFloat32(reader.cursor); err != nil {
			return err
		}
	}
	reader.modifier.Volume = &v
	return nil
}

func (reader *nifRecordReader) readNiPSysEmitterCtlr() error {
	if err := reader.readTrackedController(); err != nil {
		return err
	}
	name, err := reader.cursor.sizedString()
	if err != nil {
		return fmt.Errorf("particle emitter controller modifier name: %w", err)
	}
	reader.name = name

	return reader.readRef("particle-emitter-vis-interpolator")
}

func (reader *nifRecordReader) readNiBoolInterpolator() error {

	value, err := reader.cursor.u8()
	if err != nil {
		return err
	}
	if err = reader.readRef("bool-data"); err != nil {
		return err
	}
	reader.boolInput = &KFInterpolator{Scalar: float32(value), Data: reader.references[len(reader.references)-1].Value}
	return nil
}
