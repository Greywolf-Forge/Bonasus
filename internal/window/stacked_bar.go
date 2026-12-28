//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type barMaterial uint8

const (
	barFill barMaterial = iota
	barInner
	barBorder
)

type barSlice struct {
	material barMaterial
	rect     gfc.Rect
	color    [4]uint8
}

type barPart struct {
	barSlice
	node, image nodeRef
	textures    []SceneTexture
}

type barVisual struct {
	root          nodeRef
	width, height int32
	skin          theme.ProgressPaint
	parts         []barPart
}

func (s *scene) mountStackedBar(parent nodeRef, key gfc.PaintTarget, v gfc.ScreenWidget) error {
	bar := &barVisual{width: v.Rect.Width, height: v.Rect.Height}
	if bar.width > 0 && bar.height > 0 {
		skin, err := v.NamedStyle.ProgressLayers(v.Disabled)
		if err != nil {
			return err
		}
		bar.skin = skin
		bar.root = s.add(parent, "Control")
		s.set(bar.root, "set_mouse_filter", 2)
		if s.err != nil {
			return s.err
		}
		if err := bar.paint(s, v.Bar); err != nil {
			return err
		}
	}
	if s.tree.bars == nil {
		s.tree.bars = make(map[gfc.PaintTarget]*barVisual)
	}
	s.tree.bars[key] = bar
	s.tree.barOrder = append(s.tree.barOrder, bar)
	return nil
}

func (b *barVisual) slices(value *gfc.StackedBar) []barSlice {
	w, h := b.width, b.height
	if w <= 0 || h <= 0 {
		return nil
	}
	var out []barSlice
	add := func(mat barMaterial, x, y, width, height int32, color [4]uint8) {
		if width <= 0 || height <= 0 || (mat == barFill && color[3] == 0) {
			return
		}
		out = append(out, barSlice{mat, gfc.Rect{X: x, Y: y, Width: width, Height: height}, color})
	}
	var inset int32
	if b.skin.Outline {
		white := [4]uint8{255, 255, 255, 127}
		add(barFill, 0, 0, w, 1, white)
		if h > 1 {
			add(barFill, 0, h-1, w, 1, white)
		}
		add(barFill, 0, 1, 1, h-2, white)
		if w > 1 {
			add(barFill, w-1, 1, 1, h-2, white)
		}
		inset = 1
	}
	var filled int32
	for _, span := range value.Spans(max(0, w-2*inset)) {
		filled = span.X + span.Width
		if b.skin.Primitive {
			add(barFill, inset+span.X, inset, span.Width, h-2*inset, span.Color)
		} else if len(b.skin.Inner) > 0 {
			add(barInner, span.X, 0, span.Width, h, span.Color)
		}
	}
	if b.skin.Primitive {
		add(barFill, inset+filled, inset, w-2*inset-filled, h-2*inset, [4]uint8{0, 0, 0, 64})
	} else if len(b.skin.Inner) > 0 {
		add(barInner, 0, 0, filled, h, [4]uint8{0, 0, 0, 8})
		add(barInner, filled, 0, w-filled, h, [4]uint8{0, 0, 0, 64})
	}
	if len(b.skin.Border) > 0 {
		add(barBorder, 0, 0, w, h, [4]uint8{})
	}
	return out
}

func (b *barVisual) makePart(s *scene, v barSlice) (barPart, error) {
	p := barPart{barSlice: v}
	if v.material == barFill {
		p.node = s.add(b.root, "ColorRect")
		s.set(p.node, "set_mouse_filter", 2)
		return p, s.err
	}
	layers := b.skin.Border
	if v.material == barInner {
		layers = b.skin.Inner
		if b.skin.FactorLast {
			layers = slices.Clone(layers)
			i := len(layers) - 1
			layers[i] = layers[i].WithFactor(v.color)
		}
	}
	plans, why, err := s.planLayers(layers, int(b.width), int(b.height), 0)
	if err != nil {
		return p, err
	}
	if why != "" {
		return p, fmt.Errorf("stacked bar material: %s", why)
	}
	p.node = s.add(b.root, "Control")
	s.set(p.node, "set_mouse_filter", 2)
	s.set(p.node, "set_clip_contents", true)
	var receipt SceneReport
	p.image, err = s.paintLayers(p.node, plans, &receipt)
	p.textures = receipt.Textures
	return p, err
}

func (b *barVisual) paint(s *scene, value *gfc.StackedBar) error {
	specs := b.slices(value)
	next := make([]barPart, len(specs))
	newParts := make([]bool, len(specs))

	for i, v := range specs {
		if i < len(b.parts) {
			p := b.parts[i]
			if p.material == v.material && (v.material != barInner || !b.skin.FactorLast || v.color == p.color) {
				next[i] = p
				continue
			}
		}
		p, err := b.makePart(s, v)
		next[i], newParts[i] = p, true
		if err != nil || s.err != nil {
			for k := 0; k <= i; k++ {
				if newParts[k] {
					s.w.destroySceneNode(next[k].node)
				}
			}
			if err != nil {
				return err
			}
			return s.err
		}
	}
	structural := len(next) != len(b.parts) || slices.Contains(newParts, true)
	for i, v := range specs {
		p := &next[i]
		if structural {
			s.set(b.root, "move_child", p.node, i)
		}
		b.apply(s, *p, v, newParts[i])
		if s.err != nil {

			old := scene{w: s.w}
			for j, part := range b.parts {
				if structural {
					old.set(b.root, "move_child", part.node, j)
				}
				b.apply(&old, part, part.barSlice, true)
			}
			for j, created := range newParts {
				if created {
					s.w.destroySceneNode(next[j].node)
				}
			}
			return errors.Join(s.err, old.err)
		}
		p.barSlice = v
	}
	for i, p := range b.parts {
		if i >= len(next) || newParts[i] {
			s.w.destroySceneNode(p.node)
		}
	}
	b.parts = next
	return nil
}

func (b *barVisual) apply(s *scene, p barPart, v barSlice, force bool) {
	if force || p.rect != v.rect {
		s.place(p.node, v.rect)
		if p.image != nil {
			s.place(p.image, gfc.Rect{X: -v.rect.X, Width: b.width, Height: b.height})
		}
	}
	if v.material == barFill && (force || p.color != v.color) {
		c := v.color
		s.set(p.node, "set_color", rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255})
	}
}
