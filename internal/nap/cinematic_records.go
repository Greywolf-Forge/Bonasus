// SPDX-License-Identifier: MIT

package nap

import "fmt"

func (r *nifRecordReader) readEffectRecord(t string) error {
	switch t {
	case "NiParticleSystem":
		return r.readNiParticleSystem()
	case "NiPSysData", "NiMeshPSysData":
		return r.readNiPSysData(t)
	case "NiPSysAgeDeathModifier":
		return r.readNiPSysAgeDeathModifier()
	case "NiPSysBoundUpdateModifier":
		return r.readNiPSysBoundUpdateModifier()
	case "NiPSysColorModifier":
		return r.readNiPSysColorModifier()
	case "NiPSysRotationModifier":
		return r.readNiPSysRotationModifier()
	case "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysModifierActiveCtlr":
		return r.readNamedParticleController()
	case "NiPSysGravityModifier":
		return r.readNiPSysGravityModifier()
	case "NiPSysGrowFadeModifier":
		return r.readNiPSysGrowFadeModifier()
	case "NiPSysSpawnModifier":
		return r.readNiPSysSpawnModifier()
	case "NiPSysBoxEmitter", "NiPSysSphereEmitter", "NiPSysCylinderEmitter":
		return r.readNiPSysVolumeEmitter(t)
	case "NiLightDimmerController":
		return r.readTrackedController()
	case "NiPSysMeshEmitter":
		return r.readNiPSysMeshEmitter()
	case "NiPSysColliderManager":
		return r.readNiPSysColliderManager()
	case "NiPSysPlanarCollider":
		return r.readNiPSysPlanarCollider()
	case "NiPSysEmitterCtlr":
		return r.readNiPSysEmitterCtlr()
	case "NiPSysPositionModifier":
		return r.readNiPSysModifier()
	case "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr":
		return r.readTrackedClock()
	case "NiBoolInterpolator", "NiBoolTimelineInterpolator":
		return r.readNiBoolInterpolator()
	case "NiColorData", "NiBoolData", "NiPosData":
		boolean := t == "NiBoolData"
		dims := 3
		if boolean {
			dims = 1
		} else if t == "NiColorData" {
			dims = 4
		}
		c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}}
		track := c.componentKeys(dims, boolean, false)
		if c.err != nil {
			return c.err
		}
		r.cursor.offset = c.offset
		if boolean {
			r.boolKeys = &track
		} else if t == "NiColorData" {
			r.colorKeys = &track
		} else {
			r.position = &track
		}
		return nil
	case "NiFloatsExtraData", "NiIntegersExtraData":
		name, e := r.cursor.sizedString()
		if e != nil {
			return e
		}
		r.name = name
		n, e := r.cursor.u32()
		if e != nil {
			return e
		}
		return r.skipMul(uint64(n), 4, "extra data values")
	case "NiPointLight", "NiSpotLight":
		if e := r.readLight(); e != nil {
			return e
		}
		for i := range r.light.Attenuation {
			var e error
			if r.light.Attenuation[i], e = readNIFFloat32(r.cursor); e != nil {
				return e
			}
		}
		if t == "NiSpotLight" {
			var spot [2]float32
			for i := range spot {
				var err error
				spot[i], err = readNIFFloat32(r.cursor)
				if err != nil {
					return err
				}
			}
			r.light.Spot = &spot
		}
		return nil
	case "NiDitherProperty", "NiSpecularProperty":
		if e := r.readNiObjectNET(); e != nil {
			return e
		}
		return r.skip(2, "property flags")
	case "NiMaterialColorController", "NiLightColorController":
		if e := r.readTrackedController(); e != nil {
			return e
		}
		var err error
		r.colorTarget, err = r.cursor.u16()
		return err
	case "NiTransformInterpolator":
		c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}}
		v := KFInterpolator{Pose: c.pose()}
		if c.err != nil {
			return c.err
		}
		r.cursor.offset = c.offset
		if e := r.readRef("transform-data"); e != nil {
			return e
		}
		v.Data = r.references[len(r.references)-1].Value
		r.transformInterpolator = &v
		return nil
	case "NiTransformData":
		c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}}
		kv := c.record(t)
		if c.err != nil {
			return c.err
		}
		r.cursor.offset = c.offset
		r.transformData = kv.Transform
		return nil
	case "NiPoint3Interpolator":
		var v KFInterpolator
		for i := range v.Point {
			x, err := readNIFFloat32(r.cursor)
			if err != nil {
				return err
			}
			v.Point[i] = x
		}
		if err := r.readRef("point3-data"); err != nil {
			return err
		}
		v.Data = r.references[len(r.references)-1].Value
		r.pointInterpolator = &v
		return nil
	case "NiLookAtInterpolator":
		var v NIFLookAt
		var e error
		if v.Flags, e = r.cursor.u16(); e != nil {
			return e
		}
		if e = r.readRef("look-at-node"); e != nil {
			return e
		}
		if v.TargetName, e = r.cursor.sizedString(); e != nil {
			return e
		}
		if e = r.skip(32, "posed transform"); e != nil {
			return e
		}
		for _, k := range []string{"look-at-translation", "look-at-roll", "look-at-scale"} {
			if e = r.readRef(k); e != nil {
				return e
			}
		}
		r.lookAt = &v
		return nil
	case "NiCamera":
		return r.readCamera()
	default:
		return fmt.Errorf("unsupported NIF record type %s", t)
	}
}
