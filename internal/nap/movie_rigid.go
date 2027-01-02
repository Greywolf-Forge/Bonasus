// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"
)

type MovieRigid struct {
	World, Inverse              NIFMatrix3Raw
	Maps                        [4]ModelMap
	Position, Diffuse, Specular [3]NIFVec3
	Ambient                     NIFVec3
}

func cinematicGlobals(r *Rig) (map[string]NIFVec3, error) {
	out := map[string]NIFVec3{}
	if len(r.geometry.Walk.Roots) == 0 {
		return nil, errors.New("missing movie scene root")
	}
	root := int(r.geometry.Walk.Roots[0].Value)
	records := r.geometry.Walk.Records
	for i, record := range records {
		for _, ref := range record.References {
			if !strings.HasPrefix(ref.Role, "extra[") || ref.Value < 0 {
				continue
			}
			extra := records[ref.Value]
			if extra.Type != "NiStringExtraData" {
				continue
			}
			rest := strings.Trim(strings.ReplaceAll(extra.ExtraString, "\t", " "), " \r\n")
			for len(rest) >= 4 && strings.EqualFold(rest[:4], "GSC:") {
				line, next, _ := strings.Cut(rest[4:], "\n")
				rest = next
				name, getter, ok := strings.Cut(line, "=")
				name = strings.Trim(name, " \r\n")
				getter = strings.Trim(getter, " \r\n")
				if !ok || name == "" {
					return nil, errors.New("invalid source GSC assignment")
				}
				switch getter {
				case "position", "wpos", "ambient", "diffuse", "specular":
				case "lpos", "ambient_nm", "diffuse_nm", "specular_nm":
					return nil, fmt.Errorf("unsupported GSC getter %s", getter)
				default:
					continue
				}
				l := record.Light
				if l == nil {
					return nil, fmt.Errorf("GSC %s needs a light owner", name)
				}
				for j := i; j >= 0; j = r.graph[j].parent {
					if recordLink(records[j], "controller") >= 0 {
						return nil, fmt.Errorf("animated GSC owner %d", j)
					}
					if r.graph[j].parent < 0 && j != root {
						return nil, errors.New("GSC owner outside movie scene")
					}
				}
				var v NIFVec3
				switch getter {
				case "position", "wpos":
					var e error
					v, e = vertex(r.graph[i].world.t)
					if e != nil {
						return nil, e
					}
				default:
					switch getter {
					case "diffuse":
						v = l.Diffuse
					case "ambient":
						v = l.Ambient
					case "specular":
						v = l.Specular
					}
					v.X *= l.Dimmer
					v.Y *= l.Dimmer
					v.Z *= l.Dimmer
				}
				if !finite32(v.X) || !finite32(v.Y) || !finite32(v.Z) {
					return nil, errors.New("nonfinite GSC source")
				}
				if _, seen := out[name]; seen {
					return nil, fmt.Errorf("multiple source GSC assignments for %s", name)
				}
				out[name] = v
			}
		}
	}
	return out, nil
}

func rigidShaderMaps(property *NIFTexturingPropertyRaw) (maps [4]NIFTextureDescriptorRaw) {
	for i := 0; i < len(maps) && i < len(property.ShaderTextures); i++ {
		maps[i] = property.ShaderTextures[i].Texture
	}
	return maps
}

func rigidMovie(r *Rig, s RestShape, library string, g map[string]NIFVec3) (*MovieRigid, error) {
	if library != "8a7c8ff42fbb140502b07a7202340f01f18351613566dede60df0efabd0f101e" {
		return nil, fmt.Errorf("unqualified FXO library %s", library)
	}
	records := r.geometry.Walk.Records
	if records[s.Object].MaterialExtra != -1 || len(s.Data.Bitangents) != len(s.Positions) || len(s.Data.Tangents) != len(s.Positions) {
		return nil, errors.New("unqualified named material implementation or tangent basis")
	}
	var out MovieRigid
	for slot, t := range rigidShaderMaps(s.Texturing) {
		if !t.Enabled {
			continue
		}
		if t.UVSet != 0 || t.Clamp != 3 || t.Filter != 2 || t.SourceTexture < 0 {
			return nil, fmt.Errorf("unqualified Rigid20 map slot=%d uv=%d clamp=%d filter=%d transform=%t source=%d", slot, t.UVSet, t.Clamp, t.Filter, t.HasTransform, t.SourceTexture)
		}
		m, err := r.ModelMap(t.SourceTexture)
		if err != nil {
			return nil, err
		}
		out.Maps[slot] = m
	}
	for _, m := range out.Maps {
		if m.Source == nil {
			return nil, errors.New("incomplete Rigid20 source textures")
		}
	}
	world := r.graph[s.Object].world
	inv, e := world.inverse()
	if e != nil {
		return nil, e
	}
	for i := range out.World {
		out.World[i] = float32(world.basis[i])
		out.Inverse[i] = float32(inv.basis[i])
	}
	for i := range out.Position {
		for _, v := range []struct {
			name   string
			target *NIFVec3
		}{{"f3LightPos", &out.Position[i]}, {"f3DiffuseColor", &out.Diffuse[i]}, {"f4SpecularColor", &out.Specular[i]}} {
			key := fmt.Sprintf("%s%d", v.name, i+1)
			value, ok := g[key]
			if !ok {
				return nil, fmt.Errorf("Rigid20 needs current process global %s", key)
			}
			*v.target = value
		}
	}
	var ok bool
	if out.Ambient, ok = g["f3Ambient"]; !ok {
		return nil, errors.New("Rigid20 needs current process global f3Ambient")
	}
	return &out, nil
}
