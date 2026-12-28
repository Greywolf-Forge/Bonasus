//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

func (s *scene) spaceShipModel(m *privateModel, vp nodeRef, ship *gfc.SpaceShipPreview, report *SceneReport) error {
	m.autoCamera = false
	src, err := s.w.groundSource(ship.KFM, "")
	if err != nil {
		return err
	}
	v, err := src.rig.SpaceShipView(ship.Node)
	if err != nil {
		report.PendingGraphics = append(report.PendingGraphics, m.report.Widget+": "+err.Error())
		return nil
	}
	fov, near, far, err := v.Projection(m.rect.Width, m.rect.Height)
	if err != nil {
		return err
	}
	up := nap.NIFVec3{Z: 1}
	switch ship.UpAxis {
	case 0:
		up = nap.NIFVec3{X: 1}
	case 1:
		up = nap.NIFVec3{Y: 1}
	}
	m.camera = s.add(vp, "Camera3D")
	s.set(m.camera, "look_at_from_position", movieVector(v.Eye), movieVector(v.Aim), movieVector(up))
	s.set(m.camera, "set_perspective", float64(fov), float64(near), float64(far))
	s.set(m.camera, "make_current")
	m.actor = s.add(vp, "Node3D")
	m.report.NIF = src.path
	m.report.Sources = []string{src.kfm.Source.Layer + "/" + src.kfm.Source.Path + " " + src.kfm.SHA256, src.nif.Source.Layer + "/" + src.nif.Source.Path + " " + src.nif.SHA256}
	info := &SpaceShipReport{Project: ship.Project, Part: ship.Part, Art: ship.Art, UpAxis: ship.UpAxis, FileRow: ship.FileRow, ComponentRow: ship.ComponentRow, Root: v.Root, Camera: v.Camera, Target: v.Target, Eye: v.Eye, Aim: v.Aim, VerticalFOV: fov, Near: near, Far: far}
	m.report.SpaceShip = info
	for _, part := range v.Parts {
		sh := &part.Shape
		if sh.Texturing == nil || len(sh.TextureFiles) < 4 || sh.TextureFiles[0] != "" || sh.TextureFiles[2] == "" || sh.TextureFiles[3] == "" || part.Environment == "" || sh.Material == nil || sh.Alpha == nil {
			report.PendingGraphics = append(report.PendingGraphics, src.path+"/"+sh.Name+": unavailable private component stages")
			continue
		}
		if sh.Texturing.ApplyMode != 2 || sh.Texturing.Textures[2].HasTransform || sh.Texturing.Textures[3].HasTransform {
			report.PendingGraphics = append(report.PendingGraphics, src.path+"/"+sh.Name+": unsupported private stage transform or apply mode")
			continue
		}
		if err := s.shipReflection(m, src, part, report); err != nil {
			return err
		}
		info.Geometry = append(info.Geometry, sh.Object)
		m.report.Shapes++
		m.report.Triangles += len(sh.Data.TriangleIndices) / 3
	}
	return s.err
}

func (s *scene) shipReflection(m *privateModel, src loadedGround, part nap.SpaceShipPart, report *SceneReport) error {
	info, sh := m.report.SpaceShip, &part.Shape
	env, err := s.w.loadModelTexture(src.path, part.Environment)
	if err != nil {
		return err
	}
	for _, slot := range []int{2, 3} {
		tex, err := s.w.loadModelTexture(src.path, sh.TextureFiles[slot])
		if err != nil {
			return err
		}
		code, err := shipShader(part, slot, env)
		if err != nil {
			return err
		}
		m.figures.parts = append(m.figures.parts, spatialPart{points: make([][3]float32, len(sh.Positions)), normalSource: nifStream(sh.Normals)})
		mesh := &m.figures.parts[len(m.figures.parts)-1]
		flagPositions(mesh, sh)
		if err = s.w.createSpatialPartUnderTarget(m.actor, m.displayTarget, sh, mesh, tex, code, slot); err != nil {
			return err
		}
		s.set(mesh.node, "set_sorting_use_aabb_center", false)
		s.set(mesh.node, "set_sorting_offset", float64(info.Passes))
		if slot == 3 {
			if err = bindSpatialTexture(mesh, "env_tex", env); err != nil {
				return err
			}
			report.Textures = append(report.Textures, env.info)
		}
		report.Textures = append(report.Textures, tex.info)
		info.Passes++
	}

	return s.err
}

func shipShader(part nap.SpaceShipPart, slot int, env cachedTexture) (string, error) {
	sh := part.Shape
	t := sh.Texturing.Textures[slot]
	raster, err := spatialBodyRaster(&sh, false)
	if err != nil {
		return "", err
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", err
	}
	if mode != "blend_mix" || sh.Alpha.Flags&1 == 0 {
		return "", errors.New("unsupported spaceship source blend")
	}
	filter, err := spatialFilter(t.Filter)
	if err != nil {
		return "", err
	}
	if t.Clamp != 0 && t.Clamp != 3 {
		return "", errors.New("unsupported mixed-axis spaceship sampler")
	}
	cut := spatialAlphaCut(sh.Alpha)
	head := func(mode string) string {
		return "shader_type spatial;render_mode unshaded," + raster + "," + mode + ";uniform sampler2D albedo_tex:" + filter + "," + spatialSamplerWrap(t.Clamp) + ";uniform float opacity=1.;\n"
	}
	if slot == 3 {
		f, err := spatialFilter(part.Sampler.Filter)
		if err != nil {
			return "", err
		}
		wrap := spatialSamplerWrap(part.Sampler.Clamp)
		code := head("blend_add") + "uniform sampler2D env_tex:" + f + "," + wrap + ";varying vec2 sphere_uv;\nvoid vertex(){vec3 n=normalize(vec3(CUSTOM0.x,CUSTOM0.z,-CUSTOM0.y));vec3 eye=normalize(CAMERA_POSITION_WORLD-VERTEX);vec3 r=reflect(-eye,n);vec3 b=vec3(r.x,-r.z,r.y);sphere_uv=vec2(dot(b," + lightRGB(part.EnvU) + "),dot(b," + lightRGB(part.EnvV) + "))*.5+vec2(.5);}\nvoid fragment(){float alpha=opacity;" + cut + "ALBEDO=clamp(texture(env_tex,sphere_uv).rgb*texture(albedo_tex,UV).rgb,vec3(0.),vec3(1.));ALPHA=alpha;}"
		return spatialMips(code, env, int(part.Sampler.Filter), "env_tex", "env_tex", wrap), nil
	}
	lighting, err := shipLighting(part)
	if err != nil {
		return "", err
	}
	return head(mode) + lighting + "void fragment(){vec4 detail=texture(albedo_tex,UV);float alpha=clamp(2.*detail.a*lit_alpha,0.,1.);" + cut + "ALBEDO=clamp(2.*detail.rgb*lit_rgb,vec3(0.),vec3(1.));ALPHA=alpha;}", nil
}

func shipLighting(part nap.SpaceShipPart) (string, error) {
	sh := part.Shape
	mat, vertex := sh.Material, sh.Raster.Vertex
	if mat == nil || vertex == nil || vertex.Light != 1 || (vertex.Vertex != 0 && vertex.Vertex != 2) {
		return "", errors.New("unsupported ship vertex material")
	}
	var declarations, body strings.Builder
	declare := func(name string, v nap.NIFVec3) string {
		fmt.Fprintf(&declarations, "uniform vec3 %s=%s;\n", name, lightRGB(v))
		return name
	}
	ambient, diffuse := declare("ship_ambient", mat.Ambient), declare("ship_diffuse", mat.Diffuse)
	declare("ship_emissive", mat.Emissive)
	alpha := "opacity"
	if vertex.Vertex == 2 {
		if len(sh.Data.VertexColors) != len(sh.Positions) {
			return "", errors.New("missing ship vertex colors")
		}
		ambient, diffuse, alpha = "COLOR.rgb", "COLOR.rgb", "COLOR.a"
	}
	body.WriteString("varying vec3 lit_rgb;varying float lit_alpha;\nvoid vertex(){vec3 pos=vec3(VERTEX.x,-VERTEX.z,VERTEX.y);vec3 n=normalize(CUSTOM0.xyz);vec3 lit=ship_emissive;\n")
	for j, l := range part.Lights {
		src := l.Source
		a := src.Attenuation
		prefix := fmt.Sprintf("lamp%d_", j)
		pos := declare(prefix+"pos", l.Position)
		am := declare(prefix+"ambient", scaleRGB(src.Ambient, src.Dimmer))
		di := declare(prefix+"diffuse", scaleRGB(src.Diffuse, src.Dimmer))
		fmt.Fprintf(&body, "{vec3 delta=%s-pos;float d=length(delta);vec3 L=delta/d;float att=1.0/(%s+%s*d+%s*d*d);", pos, shaderFloat(a[0]), shaderFloat(a[1]), shaderFloat(a[2]))
		if spot := src.Spot; spot != nil {
			direction := declare(prefix+"dir", l.Direction)
			phi := float32(float64(math.Float32frombits(0x40490fdb)) * float64(spot[0]) * float64(math.Float32frombits(0x3c360b61)))
			outer := shaderFloat(float32(math.Cos(float64(phi) * .5)))
			fmt.Fprintf(&body, "float rho=dot(-normalize(%s),L);att*=rho<=%s?0.:pow(clamp((rho-%s)/(1.-%s),0.,1.),%s);", direction, outer, outer, outer, shaderFloat(spot[1]))
		}
		fmt.Fprintf(&body, "lit+=(%s*%s+%s*%s*max(dot(n,L),0.))*att;}\n", ambient, am, diffuse, di)
	}
	body.WriteString("lit_rgb=clamp(lit,vec3(0.),vec3(1.));lit_alpha=" + alpha + ";}\n")
	return declarations.String() + body.String(), nil
}

func shipBaseShader(part nap.SpaceShipPart) (string, int, error) {
	sh := &part.Shape
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	mode, output, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", 0, err
	}
	lighting, err := shipLighting(part)
	if err != nil {
		return "", 0, err
	}
	slot := -1
	header := "shader_type spatial;render_mode unshaded," + raster + "," + mode + ";uniform float opacity=1.;\n" + blendProgram(mode)
	primary := "vec4(1.)"
	if sh.Texturing != nil {
		if sh.Texturing.ApplyMode != 2 || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || len(sh.Texturing.Textures) == 0 {
			return "", 0, errors.New("missing ship BASE texture")
		}
		for _, extra := range sh.TextureFiles[1:] {
			if extra != "" {
				return "", 0, errors.New("unsupported additional ship texture stage")
			}
		}
		slot = 0
		t := sh.Texturing.Textures[slot]
		filter, e := spatialFilter(t.Filter)
		if e != nil {
			return "", 0, e
		}
		uv, transform, e := spatialTextureUV(t)
		if e != nil {
			return "", 0, e
		}
		header += "uniform sampler2D albedo_tex:" + filter + "," + spatialSamplerWrap(t.Clamp) + ";\n" + transform
		primary = "texture(albedo_tex," + uv + ")"
	}
	cut := ""
	if sh.Alpha != nil {
		cut = spatialAlphaCut(sh.Alpha)
	}
	return header + lighting + "void fragment(){vec4 base=" + primary + ";float alpha=base.a*lit_alpha;" + cut + "ALBEDO=base.rgb*lit_rgb;" + output + "}", slot, nil
}
