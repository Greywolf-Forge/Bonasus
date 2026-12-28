//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func sceneSunView(sh *nap.RestShape) *nap.RestShape {
	if sh.Raster.Vertex != nil {
		return sh
	}
	view := *sh
	view.Raster.Vertex = &nap.VertexColorMode{Flags: 1, Light: 1}
	return &view
}

func (l *Land) featureSunShader(sh *nap.RestShape, sp *spatialPart) (string, int, error) {
	v := sh.Raster.Vertex
	if v == nil || v.Light != 1 || (v.Vertex != 0 && v.Vertex != 2) || sh.Material == nil || sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Normals) != len(sh.Positions) || len(sh.Data.Normals) != len(sh.Positions) || v.Vertex == 2 && len(sh.Data.VertexColors) != len(sh.Positions) {
		return "", 0, errors.New("unsupported feature sun inputs")
	}
	view, err := sceneBaseView(sh)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := currentRigidPrimaryShader(view, sp, l.units.fogWidth, l.units.fogHeight, false)
	if err == nil {
		code, err = sceneMaterialLayers(code, sh, "current_primary0.a")
	}
	if err == nil {
		for i, n := range sh.Normals {
			sp.normalSource[i] = [3]float32{n.X, n.Y, n.Z}
		}
	}
	return code, slot, err
}

func sampledOneOneProgram(sh *nap.RestShape, part *spatialPart, fw, fh int, sun bool) (string, int, error) {
	if !currentRigidSpecularQualified(sh) || len(sh.Positions) == 0 || sh.Raster.Vertex.Vertex == 2 && len(sh.Data.VertexColors) != len(sh.Positions) {
		return "", 0, errors.New("incomplete sampled ONE/ONE material")
	}
	if sun {
		if len(sh.Normals) != len(sh.Positions) || len(sh.Data.Normals) != len(sh.Positions) {
			return "", 0, errors.New("incomplete sampled ONE/ONE normal stream")
		}
		code, slot, err := currentRigidPrimaryShader(sh, part, fw, fh, false)
		if err == nil {
			for j, n := range sh.Normals {
				part.normalSource[j] = [3]float32{n.X, n.Y, n.Z}
			}
		}
		return code, slot, err
	}
	return sampledEmissiveProgram(sh, part, fw, fh, false)
}

func sampledEmissiveProgram(sh *nap.RestShape, part *spatialPart, fw, fh int, clipBlack bool) (string, int, error) {
	view, err := sceneBaseView(sh)
	if err != nil {
		return "", 0, err
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := currentRigidSurfaceShader(view, raster, spatialCurrentPrimary, nil)
	if err != nil {
		return "", 0, err
	}
	vertex := sh.Raster.Vertex.Vertex == 2
	part.currentLight = &currentRigidLight{vertexDiffuse: vertex}
	if vertex {
		part.colors = make([][4]byte, len(sh.Data.VertexColors))
		for i, v := range sh.Data.VertexColors {
			part.colors[i] = packedCityColor(v)
		}
	}
	code, err = sceneMaterialLayers(code, sh, "current_primary0.a")
	if err != nil {
		return "", 0, err
	}
	return emitMapEmissivePrimary(code, fw, fh, vertex, clipBlack), slot, nil
}

func (l *Land) bindFeatureSun(sp *spatialPart, sh *nap.RestShape, yaw float32) error {
	sn, cs := math.Sincos(float64(yaw))
	rows := [3][3]float32{{float32(cs), -float32(sn), 0}, {float32(sn), float32(cs), 0}, {0, 0, 1}}
	return l.bindSceneSun(sp, sh, rows, true)
}

func (l *Land) bindSceneSun(sp *spatialPart, sh *nap.RestShape, rows [3][3]float32, normalize bool) error {
	light := l.window.textures.light
	if light == nil || !light.sun.Enabled {
		return errors.New("scene lacks active sun")
	}
	sun, err := light.sun.FixedFunctionSun()
	if err != nil {
		return err
	}
	d, err := sun.IncomingDirection()
	if err != nil {
		return err
	}
	s := scene{w: l.window}
	set := func(name string, v any) { sp.currentParameter(&s, name, v) }
	set("current_normal_x", vec3{rows[0][0], rows[0][1], rows[0][2]})
	set("current_normal_y", vec3{rows[1][0], rows[1][1], rows[1][2]})
	set("current_normal_z", vec3{rows[2][0], rows[2][1], rows[2][2]})
	set("current_normalize", normalize)
	set("current_light_direction", vec3{d[0], d[1], d[2]})
	set("current_light_ambient", vec3{sun.Ambient[0], sun.Ambient[1], sun.Ambient[2]})
	set("current_light_diffuse", vec3{sun.Diffuse[0], sun.Diffuse[1], sun.Diffuse[2]})
	set("current_vertex_diffuse", sh.Raster.Vertex.Vertex == 2)
	sp.publishMaterialColors(&s, sh.Material, false)
	if sp.currentLight != nil && sp.currentLight.specularProgram {
		state := l.window.OrdinaryLightingState()
		if err := currentOrdinarySpecularState(state); err != nil {
			return err
		}
		set("current_local_viewer", state.LocalViewer)
		set("current_color_vertex", state.ColorVertex)
		set("current_has_color0", len(sp.colors) > 0)
		set("current_specular_source", int(state.SpecularMaterialSource))
		set("current_light_specular", vec3{sun.Specular[0], sun.Specular[1], sun.Specular[2]})
		if s.err != nil {
			return s.err
		}
		set("current_specular_enabled", true)
		sp.currentLight.specularEnabled = s.err == nil
	}
	return s.err
}
