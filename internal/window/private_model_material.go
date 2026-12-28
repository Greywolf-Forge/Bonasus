//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func privateUntexturedShader(sh *nap.RestShape, lights []nap.StaticLightRig) (string, int, error) {
	mode := sh.Raster.Vertex
	if sh.Texturing != nil || len(sh.TextureFiles) != 0 || sh.Shader != "" || sh.Material == nil ||
		len(sh.Normals) != len(sh.Positions) || mode == nil || mode.Light != 1 ||
		(mode.Vertex != 0 && mode.Vertex != 2) || !currentRigidSpecularQualified(sh) {
		return "", 0, errors.New("unbound private untextured primary material")
	}
	if mode.Vertex == 2 && len(sh.Data.VertexColors) != len(sh.Positions) {
		return "", 0, errors.New("private untextured MCS2 has no complete COLOR0 stream")
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := spatialShader(sh, [3]float32{}, raster, spatialCurrentPrimary)
	if err != nil {
		return "", 0, err
	}
	ambient, diffuse, alpha := privateMaterialSources(mode.Vertex == 2, "private_ambient", "private_diffuse")
	prefix := "uniform vec3 private_emissive=" + lightRGB(sh.Material.Emissive) + ";uniform vec3 private_ambient=" + lightRGB(sh.Material.Ambient) + ";uniform vec3 private_diffuse=" + lightRGB(sh.Material.Diffuse) + ";varying vec4 current_primary0;void vertex(){vec3 pos=(MODEL_MATRIX*vec4(VERTEX,1.)).xyz;vec3 n=normalize(mat3(MODEL_MATRIX)*vec3(CUSTOM0.x,CUSTOM0.z,-CUSTOM0.y));vec3 lit=private_emissive;"
	terms, err := privateLightTerms(lights, ambient, diffuse)
	if err != nil {
		return "", 0, err
	}
	prefix += terms
	prefix += "current_primary0=vec4(clamp(lit,vec3(0.),vec3(1.)),clamp(" + alpha + ",0.,1.));}"
	return strings.Replace(code, "void fragment()", prefix+"void fragment()", 1), slot, nil
}

func privateMaterialSources(vertexDiffuse bool, ambient, diffuse string) (string, string, string) {
	if vertexDiffuse {
		return "CUSTOM3.rgb", "CUSTOM3.rgb", "CUSTOM3.a"
	}
	return ambient, diffuse, "opacity"
}

func privateLightTerms(lights []nap.StaticLightRig, ambient, diffuse string) (string, error) {
	code := ""
	for _, l := range lights {
		rgb := func(a [3]float32) string {
			return lightRGB(nap.NIFVec3{X: a[0] * l.Dimmer, Y: a[1] * l.Dimmer, Z: a[2] * l.Dimmer})
		}
		if l.Point != nil {
			v := l.Point.Position
			var falloff string
			if l.Point.Source.Spot != nil {
				axis, cone, err := fixedSpotCone(nap.CurrentLightState{Value: l.Point.Source,
					Direction: nap.NIFVec3{X: l.Direction[0], Y: l.Direction[2], Z: -l.Direction[1]}})
				if err != nil {
					return "", err
				}
				if cone.X >= 1 || cone.Y < 0 {
					return "", errors.New("invalid static spotlight cone")
				}
				incoming := lightRGB(nap.NIFVec3{X: -axis.X, Y: -axis.Y, Z: -axis.Z})
				falloff = fmt.Sprintf("*(d>0.0 && dot(%[1]s,delta/d)>%[2]s ? pow(clamp((dot(%[1]s,delta/d)-%[2]s)/(1.0-%[2]s),0.0,1.0),%[3]s) : 0.0)", incoming, shaderFloat(cone.X), shaderFloat(cone.Y))
			}
			code += localLightShaderTerms(nap.NIFVec3{X: v.X, Y: v.Z, Z: -v.Y}, ambient, diffuse, rgb(l.Ambient), rgb(l.Diffuse), l.Point.Source.Attenuation, falloff)
			continue
		}
		dir := nap.NIFVec3{X: -l.Direction[0], Y: -l.Direction[2], Z: l.Direction[1]}
		code += "lit+=" + rgb(l.Ambient) + "*" + ambient + "+" + rgb(l.Diffuse) + "*" + diffuse + "*max(0.,dot(n," + lightRGB(dir) + "));"
	}
	return code, nil
}
