// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type ParticleLighting struct {
	CurrentMaterial bool
	VertexEmissive  bool
	VertexDiffuse   bool
	NeedsPrior      bool
	Issue           string
	Sun             bool
}

type ParticleMaterialHistory struct {
	previous *CityParticleView
	mode     uint32
	known    bool
}

func (h *ParticleMaterialHistory) Reach(v *CityParticleView) ParticleLighting {
	t := v.Template
	if h.previous == nil || h.previous.parent != v.parent || h.previous.Template.materialEpoch != t.materialEpoch {
		h.known = false
	}
	h.previous = v
	var out ParticleLighting
	if v.Current.Active == 0 || !v.Visible() {
		return out
	}

	if t.DrawIssue != "" || !t.simplePath || v.parent.model.Scale == 0 || t.Surface.Shader != "" || t.Raster.Vertex == nil || t.Surface.Texturing == nil || t.Surface.Texturing.ApplyMode != 2 {
		h.known = false
		return out
	}
	mode := t.Raster.Vertex
	if mode.Vertex > 2 || mode.Light > 1 {
		h.known = false
		return out
	}
	if mode.Light == 0 && mode.Vertex == 1 {
		return out
	}
	scope := v.LightScope()
	sun := scope == nap.CurrentLightsSun && mode.Light == 1 && mode.Vertex == 2
	if scope != nap.CurrentLightsEmpty && !sun {
		h.known = false
		if scope == nap.CurrentLightsPresent {
			out.Issue = "particle CURRENT inherits lights; light evaluation is not bound"
		} else {
			out.Issue = "particle CURRENT light scope is unknown"
		}
		return out
	}
	if v.Current.Bound.Radius <= 0 {
		h.known = false
		out.NeedsPrior = true
		return out
	}

	if sun {
		h.mode, h.known = mode.Vertex, true
		return ParticleLighting{CurrentMaterial: true, VertexDiffuse: true, Sun: true}
	}
	if mode.Light == 1 {
		h.mode, h.known = mode.Vertex, true
	} else if !h.known {
		out.NeedsPrior = true
		return out
	} else if h.mode == 1 {
		h.mode = 0
	}

	if t.scopedEffect {
		return out
	}
	out.CurrentMaterial = true
	out.VertexDiffuse = h.mode == 2
	out.VertexEmissive = h.mode == 1
	return out
}
