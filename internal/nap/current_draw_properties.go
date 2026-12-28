// SPDX-License-Identifier: MIT
package nap

import "math"

type drawProperties [4]*currentUnitPropertyObservation

type drawPropertyMemo struct {
	previous, values drawProperties
	maps             []NIFTextureDescriptorRaw
	owners           [len(drawProperties{})]*currentPropertyLifetime
	n                int
}

func (m *drawPropertyMemo) detached() drawProperties {
	out := m.values
	for i, v := range out {
		if v == nil || v.texturing == nil {
			continue
		}
		t := v.texturing
		if len(t.ShaderTextures) != 0 || len(t.Textures) != 0 && reusableDrawMaps(t) == nil {
			out[i] = nil
		}
	}
	return out
}

func sameDrawProperty(v currentUnitPropertyObservation, old *currentUnitPropertyObservation, maps []NIFTextureDescriptorRaw) bool {
	if a, b := v.material, old.material; a != b {
		if a == nil || b == nil || a.LegacyFlags != b.LegacyFlags ||
			!sameProjectedVec3(a.Ambient, b.Ambient) || !sameProjectedVec3(a.Diffuse, b.Diffuse) ||
			!sameProjectedVec3(a.Specular, b.Specular) || !sameProjectedVec3(a.Emissive, b.Emissive) ||
			math.Float32bits(a.Glossiness) != math.Float32bits(b.Glossiness) || math.Float32bits(a.Alpha) != math.Float32bits(b.Alpha) {
			return false
		}
		v.material = b
	}
	if a, b := v.alpha, old.alpha; a != b {
		if a == nil || b == nil || a.Flags != b.Flags || a.Threshold != b.Threshold {
			return false
		}
		v.alpha = b
	}
	if a, b := v.texturing, old.texturing; a != nil || b != nil {

		if a == nil || b == nil || len(a.ShaderTextures) != 0 || len(b.ShaderTextures) != 0 || (a.ShaderTextures == nil) != (b.ShaderTextures == nil) ||
			a.LegacyFlags != b.LegacyFlags || a.ApplyMode != b.ApplyMode ||
			len(maps) != len(b.Textures) || (maps == nil) != (b.Textures == nil) || len(maps) > 0 && &maps[0] != &b.Textures[0] ||
			math.Float32bits(a.EnvMapLumaBias.X) != math.Float32bits(b.EnvMapLumaBias.X) ||
			math.Float32bits(a.EnvMapLumaBias.Y) != math.Float32bits(b.EnvMapLumaBias.Y) ||
			!sameProjectedVec4(a.BumpMapMatrix, b.BumpMapMatrix) {
			return false
		}
		v.texturing = b
	}
	return v == *old && math.Float32bits(v.fogDepth) == math.Float32bits(old.fogDepth) && sameProjectedVec3(v.fogColor, old.fogColor)
}
