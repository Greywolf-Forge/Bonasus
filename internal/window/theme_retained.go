//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type themePaintLeaf struct {
	node         nodeRef
	plan         themeDraw
	ready, shown bool
}

func themeProgram(p themeDraw) string {
	if p.gridClamp {
		return gridClampShader
	}
	if p.layer.Overwrite {

		head := "shader_type canvas_item;render_mode unshaded,blend_disabled;uniform vec4 source_factor=vec4(1.0);"
		if p.layer.SignedRGB {
			return head + "varying vec4 factor;void vertex(){factor=COLOR*source_factor;}void fragment(){vec4 t=texture(TEXTURE,UV);COLOR=vec4(clamp(t.rgb+factor.rgb-vec3(0.5),vec3(0.0),vec3(1.0)),t.a*factor.a);}"
		}
		return head + "void fragment(){COLOR*=source_factor;}"
	}
	if p.layer.SignedRGB {
		blend := "blend_mix"
		if p.layer.Add {
			blend = "blend_add"
		}
		return "shader_type canvas_item;render_mode unshaded," + blend + ";varying vec4 factor;void vertex(){factor=COLOR;}void fragment(){vec4 t=texture(TEXTURE,UV);COLOR=vec4(clamp(t.rgb+factor.rgb-vec3(0.5),vec3(0.0),vec3(1.0)),t.a*factor.a);}"
	}
	if p.layer.Add {
		return addThemeShader
	}
	return ""
}

func bitmapSampling(mode theme.BitmapMode) (filter, horizontal, vertical int) {
	switch mode {
	case theme.BitmapBilinear:
		return 2, 0, 0
	case theme.BitmapTile:
		return 1, 1, 1
	case theme.BitmapHBilinearVTile:
		return 2, 0, 1
	default:
		return 1, 0, 0
	}
}

func (l *themePaintLeaf) apply(s *scene, parent nodeRef, p themeDraw) error {
	first := !l.ready
	old := l.plan
	fill := p.mode == theme.BitmapFill
	if first {
		class := "NinePatchRect"
		if fill {
			class = "ColorRect"
		}
		l.node = s.add(parent, class)
		s.set(l.node, "set_mouse_filter", 2)
		if !fill {
			s.set(l.node, "set_focus_mode", 0)
			s.set(l.node, "set_draw_behind_parent", true)
			if s.err != nil {
				return s.err
			}
			if err := s.panelPatch(l.node, p.tex, p.region, themeProgram(p)); err != nil {
				return err
			}
		}
	} else if fill != (old.mode == theme.BitmapFill) || themeProgram(p) != themeProgram(old) {
		return fmt.Errorf("retained theme leaf changed class/material owner")
	}
	if fill {
		if first || old.layer.Modulate != p.layer.Modulate {
			m := p.layer.Modulate
			s.set(l.node, "set_color", rgba{float32(m[0]) / 255, float32(m[1]) / 255, float32(m[2]) / 255, float32(m[3]) / 255})
		}
	} else {
		if !first && (p.tex.ref != old.tex.ref || p.region != old.region) {
			if err := s.panelPatch(l.node, p.tex, p.region, ""); err != nil {
				return err
			}
		}
		if first && p.borderOnly || !first && old.borderOnly != p.borderOnly {
			s.set(l.node, "set_draw_center", !p.borderOnly)
		}
		if p.gridClamp && (first || old.region != p.region || old.layer.Margin != p.layer.Margin) {
			if !s.checkNativeGuard() {
				return s.err
			}
			material := s.borrowedNode(l.node, "get_material")
			lo, hi := p.gridCenter()
			s.set(material, "set_shader_parameter", "center_begin", lo)
			s.set(material, "set_shader_parameter", "center_end", hi)
			if s.err != nil {
				return s.err
			}
		}
		filter, horizontal, vertical := bitmapSampling(p.mode)
		previous, oldH, oldV := bitmapSampling(old.mode)
		if first || filter != previous {
			s.set(l.node, "set_texture_filter", filter)
		}
		if first || horizontal != oldH {
			s.set(l.node, "set_h_axis_stretch_mode", horizontal)
		}
		if first || vertical != oldV {
			s.set(l.node, "set_v_axis_stretch_mode", vertical)
		}

		for i, n := range p.layer.Margin {
			if first || n != old.layer.Margin[i] {
				s.set(l.node, "set_patch_margin", i, n)
			}
		}
		if first || p.layer.Modulate != old.layer.Modulate {
			m := p.layer.Modulate
			if p.layer.Overwrite {
				if err := s.panelFactor(l.node, m); err != nil {
					return err
				}
				m = [4]uint8{255, 255, 255, 255}
			}
			s.set(l.node, "set_self_modulate", rgba{float32(m[0]) / 255, float32(m[1]) / 255, float32(m[2]) / 255, float32(m[3]) / 255})
		}
	}
	if first || p.dest.X != old.dest.X || p.dest.Y != old.dest.Y {
		s.set(l.node, "set_position", vec2{float32(p.dest.X), float32(p.dest.Y)})
	}
	if first || p.dest.Width != old.dest.Width || p.dest.Height != old.dest.Height {
		s.set(l.node, "set_size", vec2{float32(p.dest.Width), float32(p.dest.Height)})
	}
	if !first && !l.shown {
		s.set(l.node, "set_visible", true)
	}
	l.plan, l.ready, l.shown = p, true, true
	return s.err
}

func (l *themePaintLeaf) hide(s *scene) {
	if l.ready && l.shown {
		s.set(l.node, "set_visible", false)
		l.shown = false
	}
}
func themeReceipt(p themeDraw) SceneTexture {
	r := p.tex.info
	v := p.region
	r.Region = []uint32{uint32(v[0]), uint32(v[1]), uint32(v[2]), uint32(v[3])}
	return r
}

type themePaintGroup struct {
	root   nodeRef
	layer  theme.PanelLayer
	leaves []*themePaintLeaf
}
type resizeThemePaint struct {
	root       nodeRef
	groups     []themePaintGroup
	rect       gfc.Rect
	placed     bool
	generation uint64
	textures   []SceneTexture
}

func (g *themePaintGroup) reserve(s *scene, plans []themeDraw) error {
	for len(g.leaves) < len(plans) {
		leaf := &themePaintLeaf{}
		if err := leaf.apply(s, g.root, plans[len(g.leaves)]); err != nil {
			return err
		}
		leaf.hide(s)
		g.leaves = append(g.leaves, leaf)
	}
	return s.err
}

func (s *scene) newResizeThemePaint(parent nodeRef, layers []theme.PanelLayer, rect gfc.Rect, axis int) (*resizeThemePaint, error) {
	p := &resizeThemePaint{root: s.add(parent, "Control"), generation: s.w.textures.generation}
	s.set(p.root, "set_mouse_filter", 2)
	s.set(p.root, "set_visible", false)
	for _, layer := range layers {

		group := themePaintGroup{root: s.add(p.root, "Control"), layer: layer}
		s.set(group.root, "set_mouse_filter", 2)

		for _, length := range []int32{1, 2, int32(layer.Indent[axis] + layer.Indent[axis+2] + layer.Margin[axis] + layer.Margin[axis+2] + 1)} {
			r := rect
			if axis == 0 {
				r.Width = length
			} else {
				r.Height = length
			}
			plans, why, err := s.planLayers([]theme.PanelLayer{layer}, int(r.Width), int(r.Height), 0)
			if err != nil {
				return nil, err
			}
			if why == "" {
				if err := group.reserve(s, plans); err != nil {
					return nil, err
				}
			}
		}
		p.groups = append(p.groups, group)
	}
	return p, p.update(s, rect)
}

func (p *resizeThemePaint) update(s *scene, rect gfc.Rect) error {
	if p.generation != s.w.textures.generation {
		return fmt.Errorf("retained theme texture generation changed")
	}
	if rect.Width < 0 || rect.Height < 0 {
		return fmt.Errorf("negative retained theme extent")
	}
	if p.placed && rect == p.rect {
		return nil
	}
	resize := !p.placed || rect.Width != p.rect.Width || rect.Height != p.rect.Height
	if resize {
		plans := make([][]themeDraw, len(p.groups))
		if rect.Width > 0 && rect.Height > 0 {
			for i, g := range p.groups {
				part, why, err := s.planLayers([]theme.PanelLayer{g.layer}, int(rect.Width), int(rect.Height), 0)
				if err != nil {
					return err
				}
				if why != "" {
					return fmt.Errorf("retained Scroll paint: %s", why)
				}
				plans[i] = part
			}
		}
		p.textures = p.textures[:0]
		for i, part := range plans {
			g := &p.groups[i]
			if err := g.reserve(s, part); err != nil {
				return err
			}
			for j, l := range g.leaves {
				if j >= len(part) {
					l.hide(s)
					continue
				}
				if err := l.apply(s, g.root, part[j]); err != nil {
					return err
				}
				if part[j].mode != theme.BitmapFill {
					p.textures = append(p.textures, themeReceipt(part[j]))
				}
			}
		}
	}
	if !p.placed || rect.X != p.rect.X || rect.Y != p.rect.Y {
		s.set(p.root, "set_position", vec2{float32(rect.X), float32(rect.Y)})
	}
	if resize {
		s.set(p.root, "set_size", vec2{float32(rect.Width), float32(rect.Height)})
	}
	if !s.checkNativeGuard() {
		return s.err
	}
	p.rect, p.placed = rect, true
	return s.err
}

type resizeSkin struct {
	state  map[string]*resizeThemePaint
	active *resizeThemePaint
	name   string
}

func (s *scene) newResizeSkin(parent nodeRef, rect gfc.Rect, axis int, resolve func(string) ([]theme.PanelLayer, error)) (resizeSkin, error) {
	k := resizeSkin{state: map[string]*resizeThemePaint{}}
	var materials [][]theme.PanelLayer
	var paints []*resizeThemePaint
	for _, state := range []string{"Default", "Rollover", "Press", "Disable", "Winoff", "WinoffRollover", "WinoffPress", "WinoffDisable"} {
		layers, err := resolve(state)
		if err != nil {
			return k, err
		}
		i := slices.IndexFunc(materials, func(v []theme.PanelLayer) bool { return slices.Equal(v, layers) })
		if i < 0 {
			paint, err := s.newResizeThemePaint(parent, layers, rect, axis)
			if err != nil {
				return k, err
			}
			i = len(paints)
			paints = append(paints, paint)
			materials = append(materials, layers)
		}
		k.state[state] = paints[i]
	}
	return k, nil
}

func (k *resizeSkin) show(s *scene, state string, rect gfc.Rect) error {
	p := k.state[state]
	if p == nil {
		return fmt.Errorf("missing retained Scroll paint state %s", state)
	}
	if err := p.update(s, rect); err != nil {
		return err
	}
	if k.active != p {
		if k.active != nil {
			s.set(k.active.root, "set_visible", false)
		}
		s.set(p.root, "set_visible", true)
		if !s.checkNativeGuard() {
			return s.err
		}
		k.active = p
	}
	if !s.checkNativeGuard() {
		return s.err
	}
	k.name = state
	return s.err
}
