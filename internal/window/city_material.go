//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func (n *nativeCityStructure) needsSun(light *preparedLight) bool {
	if n.light != light {
		return true
	}
	for _, current := range n.secondary {
		if !current.specularEnabled {
			return true
		}
	}
	return false
}

func citySunView(sh *nap.RestShape) *nap.RestShape {
	v := *sceneSunView(sh)
	v.Positions = v.Data.Vertices
	if v.Raster.Vertex.Vertex == 2 && len(v.Data.VertexColors) == 0 {

		vertex := *v.Raster.Vertex
		vertex.Vertex = 0
		v.Raster.Vertex = &vertex
	}
	return &v
}

func citySunShader(sh *nap.RestShape, part *spatialPart, cull string, fw, fh int) (string, int, error) {
	v := sh.Raster.Vertex
	if v == nil || v.Light != 1 || v.Vertex != 0 && v.Vertex != 2 || sh.Material == nil || len(sh.Positions) == 0 || len(sh.Data.Normals) != len(sh.Positions) || v.Vertex == 2 && len(sh.Data.VertexColors) != len(sh.Positions) {
		return "", 0, fmt.Errorf("unbound City body lighting (vertex %+v material %t points %d normals %d colors %d)", v, sh.Material != nil, len(sh.Positions), len(sh.Data.Normals), len(sh.Data.VertexColors))
	}
	if sh.Texturing == nil {
		for _, file := range sh.TextureFiles {
			if file != "" {
				return "", 0, missingMaterialBase("city texture lacks a descriptor")
			}
		}
	}
	view, err := sceneBaseView(sh)
	if err != nil {
		return "", 0, err
	}
	glow := hasSpatialGlow(sh)
	code, slot, err := spatialSurfaceShader(view, [3]float32{}, cull, spatialCurrentPrimary, false)
	if err != nil {
		return "", 0, err
	}
	prepareCurrentPrimaryStreams(sh, part)
	code = emitCurrentPrimaryAt(code, part, fw, fh, "VERTEX")
	if sceneDecal(sh) {
		code, err = sceneDecalShader(code, sh, "current_primary0.a")
		if err != nil {
			return "", 0, err
		}
		code = strings.Replace(code, "uniform sampler2D decal_tex:source_color,", "uniform sampler2D decal_tex:", 1)
	}
	if glow {
		var addition string
		code, addition, err = sceneGlowShader(code, sh)
		if err != nil {
			return "", 0, err
		}
		code, err = currentOrdinaryGlowOutput(code, sh, addition)
		if err != nil {
			return "", 0, err
		}
	} else {
		code, err = currentRetainedBaseOutput(code, sh.Alpha, slot >= 0)
		if err != nil {
			return "", 0, err
		}
	}
	if !currentRigidSpecularQualified(sh) {
		if err = currentSpecularMaterial(sh, false); err != nil {
			return "", 0, err
		}
		code, err = currentRetainedSpecularOutput(code, part, slot >= 0)
	}
	if err == nil {
		code, err = sceneDetailShader(code, sh)
	}
	return code, slot, err
}
