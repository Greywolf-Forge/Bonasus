// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/assets"

type NIFCameraLens struct {
	Frustum            [6]float32
	Viewport           [4]float32
	Orthographic       bool
	LODAdjust          float32
	Flags              uint16
	ScreenPolygonCount uint32
	ScreenTextureCount uint32

	LegacyReferenceCount uint32
}

func (r *nifRecordReader) readCamera() error {
	if e := r.readNiAVObject(); e != nil {
		return e
	}
	return r.readCameraPayload()
}

func (r *nifRecordReader) readCameraPayload() error {
	var physical *CurrentCameraState
	if stream := r.sourceStream; stream != nil {
		if stream.closed || stream.version != r.version || r.sourceRecord < 0 ||
			r.sourceRecord >= len(stream.records) || stream.loadIndex != r.sourceRecord {
			return unsupportedCurrent("SOURCE Camera Load lacks its reached table receiver")
		}
		entry := &stream.records[r.sourceRecord]
		node := entry.av
		if entry.kind != "NiCamera" || !entry.avOwned || node == nil ||
			node.record == nil || node.record.Type != "NiCamera" || node.camera == nil || node.origin != nil {
			return unsupportedCurrent("SOURCE Camera Load lacks its actual constructed Camera")
		}
		life, err := currentAVLifetimeOf(node)
		if err != nil {
			return err
		}
		if life.terminal || life.references == 0 {
			return unsupportedCurrent("SOURCE Camera Load requires its live owning table slot")
		}
		physical = node.camera
	}
	var v NIFCameraLens
	var e error

	if r.version >= 0x0a000102 {
		if v.Flags, e = r.cursor.u16(); e != nil {
			return e
		}
	}
	read := func(group, target []float32) error {
		for i := range group {
			f, e := readNIFFloat32(r.cursor)
			if e != nil {
				return e
			}
			group[i] = f
			if target != nil {
				target[i] = f
			}
		}
		return nil
	}
	var frustum, viewport []float32
	if physical != nil {
		frustum, viewport = physical.Frustum[:], physical.Viewport[:]
	}
	if e := read(v.Frustum[:], frustum); e != nil {
		return e
	}
	if r.version >= 0x0a000105 {
		value, err := r.cursor.u8()
		if err != nil {
			return err
		}

		v.Orthographic = value != 0
	}
	if physical != nil {

		physical.Orthographic = v.Orthographic
	}
	if e = read(v.Viewport[:], viewport); e != nil {
		return e
	}
	if v.LODAdjust, e = readNIFFloat32(r.cursor); e != nil {
		return e
	}
	if physical != nil {
		physical.LODAdjust = v.LODAdjust
	}
	if e = r.readRef("camera-scene"); e != nil {
		return e
	}

	readLinks := func(role string) (uint32, error) {
		start := len(r.references)
		if err := r.readRefList32(role); err != nil {
			return 0, err
		}
		return uint32(len(r.references) - start), nil
	}
	if v.ScreenPolygonCount, e = readLinks("camera-screen-polygon"); e != nil {
		return e
	}
	if r.version >= 0x04010004 {
		if v.ScreenTextureCount, e = readLinks("camera-screen-texture"); e != nil {
			return e
		}
	}
	if r.version >= 0x0a000107 && r.version < 0x0a00010f {
		if v.LegacyReferenceCount, e = readLinks("camera-legacy"); e != nil {
			return e
		}
	}
	r.camera = &v
	return nil
}

type Cinematic struct {
	AssetRef
	Geometry    *Geometry
	Shapes      []RestShape
	Materials   []MovieMaterial
	Rig         *CinematicCamera
	CameraIssue string
}

func LoadCinematic(c *assets.Catalog, path string) (*Cinematic, error) {
	b, s, e := sourceBytes(c, path)
	if e != nil {
		return nil, e
	}
	m, e := DecodeGeometry(b)
	if e != nil {
		return nil, e
	}
	rig, e := m.prepareRig(b)
	if e != nil {
		return nil, e
	}
	pose := rig.Instance()
	if e = pose.Apply(nil); e != nil {
		return nil, e
	}
	movie := &Cinematic{AssetRef: s, Geometry: m, Shapes: pose.Shapes}
	movie.Materials = make([]MovieMaterial, len(movie.Shapes))
	var library string
	var globals map[string]NIFVec3
	var programErr error
	for _, sh := range movie.Shapes {
		if !sh.Hidden && sh.Shader == "TLeaderheadShaderNoSkin_20" {
			library, programErr = c.EffectLibrarySHA()
			if programErr == nil {
				globals, programErr = cinematicGlobals(rig)
			}
			break
		}
	}
	for i, sh := range movie.Shapes {
		if !sh.Hidden {
			movie.Materials[i] = prepareMovieMaterial(b, rig, sh, library, globals, programErr)
		}
	}
	movie.Rig, e = cameraRig(m.Walk, rig.graph)
	if e != nil {
		movie.CameraIssue = e.Error()
	}
	return movie, nil
}
