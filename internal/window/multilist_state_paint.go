//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
)

type multiCellPaint struct {
	root           nodeRef
	plans          []themeDraw
	leaves         []themePaintLeaf
	factor         []bool
	generation     uint64
	color          [4]uint8
	shown, painted bool
}

func (s *scene) prepareCellPaint(parent nodeRef, skin theme.MultiListSkin, bounds gfc.Rect, report *SceneReport) (*multiCellPaint, error) {
	p := &multiCellPaint{root: s.add(parent, "Control"), generation: s.w.textures.generation}
	s.set(p.root, "set_mouse_filter", 2)
	s.set(p.root, "set_visible", false)
	for i, layer := range skin.Layers {
		plans, why, err := s.planLayers([]theme.PanelLayer{layer}, int(bounds.Width), int(bounds.Height), 0)
		if err != nil {
			return nil, err
		}
		if why != "" {
			return nil, fmt.Errorf("MultiList state skin: %s", why)
		}
		for _, plan := range plans {
			leaf := themePaintLeaf{}
			if err := leaf.apply(s, p.root, plan); err != nil {
				return nil, err
			}
			p.plans = append(p.plans, plan)
			p.leaves = append(p.leaves, leaf)
			p.factor = append(p.factor, i == skin.FactorLayer)
			if plan.mode != theme.BitmapFill {
				report.Textures = append(report.Textures, themeReceipt(plan))
			}
		}
	}
	return p, s.err
}
func (p *multiCellPaint) paintFactor(s *scene, color [4]uint8, visible bool) error {
	if p.generation != s.w.textures.generation {
		return fmt.Errorf("MultiList state texture generation changed")
	}
	if !visible {
		if p.shown {
			s.set(p.root, "set_visible", false)
			p.shown = false
		}
		return s.err
	}
	if !p.painted || color != p.color {
		for i, base := range p.plans {
			if !p.factor[i] {
				continue
			}
			plan := base
			plan.layer = base.layer.WithFactor(color)
			if err := p.leaves[i].apply(s, p.root, plan); err != nil {
				return err
			}
		}
		p.color, p.painted = color, true
	}
	if !p.shown {
		s.set(p.root, "set_visible", true)
		p.shown = true
	}
	return s.err
}
