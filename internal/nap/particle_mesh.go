// SPDX-License-Identifier: MIT
package nap

type NIFMeshEmitter struct {
	NIFEmitterParameters
	Meshes                     []int32
	VelocityMode, EmissionMode uint32
	Direction                  NIFVec3
}

type NIFPlanarCollider struct {
	Bounce                               float32
	SpawnOnCollide, DieOnCollide         uint8
	SpawnModifier, Manager, Next, Object int32
	Width, Height                        float32
	XAxis, YAxis                         NIFVec3
}

func (r *nifRecordReader) readNiPSysMeshEmitter() error {
	var m NIFMeshEmitter
	if err := r.readNiPSysEmitter(&m.NIFEmitterParameters); err != nil {
		return err
	}
	first := len(r.references)
	if err := r.readRefList32("emitter-mesh"); err != nil {
		return err
	}
	m.Meshes = make([]int32, len(r.references)-first)
	for i, link := range r.references[first:] {
		m.Meshes[i] = link.Value
	}
	var err error
	if m.VelocityMode, err = r.cursor.u32(); err != nil {
		return err
	}
	if m.EmissionMode, err = r.cursor.u32(); err != nil {
		return err
	}
	if m.Direction, err = readNIFVec3(r.cursor); err != nil {
		return err
	}
	r.modifier.Mesh = &m
	return nil
}

func (r *nifRecordReader) readNiPSysColliderManager() error {
	if err := r.readNiPSysModifier(); err != nil {
		return err
	}
	first, err := r.referenceValue("first-collider")
	if err != nil {
		return err
	}
	r.modifier.FirstCollider = &first
	return nil
}

func (r *nifRecordReader) readNiPSysPlanarCollider() error {
	var v NIFPlanarCollider
	var err error
	if v.Bounce, err = readNIFFloat32(r.cursor); err != nil {
		return err
	}
	if v.SpawnOnCollide, err = r.cursor.u8(); err != nil {
		return err
	}
	if v.DieOnCollide, err = r.cursor.u8(); err != nil {
		return err
	}
	for _, link := range []struct {
		role string
		dest *int32
	}{
		{"spawn-modifier", &v.SpawnModifier}, {"collider-manager", &v.Manager},
		{"next-collider", &v.Next}, {"collider-object", &v.Object},
	} {
		if *link.dest, err = r.referenceValue(link.role); err != nil {
			return err
		}
	}
	if v.Width, err = readNIFFloat32(r.cursor); err != nil {
		return err
	}
	if v.Height, err = readNIFFloat32(r.cursor); err != nil {
		return err
	}
	if v.XAxis, err = readNIFVec3(r.cursor); err != nil {
		return err
	}
	if v.YAxis, err = readNIFVec3(r.cursor); err != nil {
		return err
	}
	r.planarCollider = &v
	return nil
}
