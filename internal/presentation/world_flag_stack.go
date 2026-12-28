// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"
	"math"
	"unicode/utf16"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

type FlagStackSource interface {
	StackFont() (*gfc.FFont, error)
	StackFloat(name string) (float32, error)
	StackColors(player int32) ([2][4]float32, error)
}

type flagStackOptions struct {
	enabled                      bool
	x, y, scale                  float32
	number, background, underlay int
}

func (s *EngineSettings) flagStackOptions() (flagStackOptions, error) {
	var zero flagStackOptions
	text, ok := s.Text("FlagStackCount")
	if !ok {
		return zero, nil
	}
	n, ok := settingNumbers(text, 7)
	bad := func() error { return fmt.Errorf("invalid FlagStackCount %q", text) }
	if !ok || (n[0] != 0 && n[0] != 1) {
		return zero, bad()
	}
	for i, v := range n {
		if math.IsNaN(v) || math.Abs(v) > math.MaxFloat32 || i >= 4 && (v < 0 || v > 4 || math.Trunc(v) != v) {
			return zero, bad()
		}
	}
	return flagStackOptions{n[0] != 0, float32(n[1]), float32(n[2]), float32(n[3]), int(n[4]), int(n[5]), int(n[6])}, nil
}

type flagStack struct {
	parent                        nap.CurrentAVSlot
	main, border                  flagTextLayer
	options                       flagStackOptions
	width, height, dx, dy, margin float32
	count                         int
	player                        int32
}

type flagTextLayer struct {
	text        *gfc.FFontText
	node, plate nap.CurrentAVSlot
	attached    bool
}

func (w *WorldFlagCurrentOwner) UpdateStack(settings *EngineSettings, src FlagStackSource, count int, player int32) (err error) {
	const dots = 7
	if err = w.require(); err != nil {
		return err
	}
	defer func() { err = w.failed(err) }()
	var opt flagStackOptions
	if count > dots {
		if opt, err = settings.flagStackOptions(); err != nil {
			return err
		}
	}
	if !opt.enabled {
		if w.stack == nil || w.stack.count == 0 {
			return nil
		}
		w.stack.count = 0
		if err = w.stack.main.show(0); err != nil {
			return err
		}
		return w.stack.border.show(0)
	}
	root, err := w.Root()
	if err != nil {
		return err
	}
	id, err := w.tree.FindNamedAV(root, "UpgradeMedallion01")
	if err != nil || id < 0 {
		return err
	}
	parent, err := w.tree.AVReference(id)
	if err != nil {
		return err
	}
	if w.stack != nil && (w.stack.parent.Borrow() != parent || w.stack.options != opt) {
		if err = w.releaseStack(); err != nil {
			return err
		}
	}
	if w.stack == nil {
		s := &flagStack{options: opt}
		w.stack = s
		if err = s.parent.Set(parent); err != nil {
			return err
		}
		var z float32
		for _, field := range []struct {
			key string
			dst *float32
		}{{"Z", &z}, {"PLATE_WIDTH", &s.width}, {"PLATE_HEIGHT", &s.height},
			{"PLATE_X", &s.dx}, {"PLATE_Y", &s.dy}, {"BORDER", &s.margin}} {
			if *field.dst, err = src.StackFloat("FLAG_STACK_COUNT_" + field.key); err != nil {
				return err
			}
		}
		font, err := src.StackFont()
		if err != nil {
			return err
		}
		for _, layer := range []*flagTextLayer{&s.main, &s.border} {
			if err = layer.initialize(font, w.tree, id, [3]float32{opt.x, opt.y, z}); err != nil {
				return err
			}
		}
	}
	s := w.stack
	if s.count == count && s.player == player {
		return nil
	}
	colors, err := src.StackColors(player)
	if err != nil {
		return err
	}
	if err = s.set(count, colors); err != nil {
		return err
	}
	s.count, s.player = count, player
	return nil
}

func (l *flagTextLayer) initialize(font *gfc.FFont, tree *nap.CurrentTree, parent int, point [3]float32) error {
	l.text = gfc.AllocateFFontText()
	if err := l.text.Initialize(tree, font); err != nil {
		return err
	}
	root, err := l.text.Root()
	if err != nil {
		return err
	}
	if err = l.node.Set(root); err != nil {
		return err
	}
	_, id, err := root.Resolve()
	if err != nil {
		return err
	}
	if err = tree.Attach(parent, id, true); err != nil {
		return err
	}
	l.attached = true
	local, err := tree.Local(id)
	if err != nil {
		return err
	}
	local.Translation = point
	return tree.SetLocal(id, local)
}

func (s *flagStack) set(count int, colors [2][4]float32) error {
	opt := s.options
	const off = 4
	palette := [5][4]float32{colors[0], colors[1], {1, 1, 1, 1}, {0, 0, 0, 1}, {}}
	number := palette[opt.number]
	alpha := 255
	if opt.number == off {
		alpha = 0
	}
	units := utf16.Encode([]rune(fmt.Sprintf("<color=%d,%d,%d,%d>%d</color>",
		int(number[0]*255), int(number[1]*255), int(number[2]*255), alpha, count)))
	if err := s.main.text.Assign(units, false); err != nil {
		return err
	}
	if opt.background != off {
		if err := s.main.text.SetCompanionColor(palette[opt.background]); err != nil {
			return err
		}
	}
	var borderScale float32
	if opt.underlay != off && s.margin > 0 {
		x, y, err := s.main.text.PlateExtents()
		if err != nil {
			return err
		}
		if x > 0 && y > 0 {
			if err = s.border.text.Assign(units, false); err != nil {
				return err
			}
			if err = s.border.text.SetCompanionColor(palette[opt.underlay]); err != nil {
				return err
			}
			if err = s.border.reshape((s.width*x+s.margin)/x, (s.height*y+s.margin)/y, s.dx, s.dy, -.3); err != nil {
				return err
			}
			borderScale = opt.scale
		}
	}
	if err := s.main.reshape(s.width, s.height, s.dx, s.dy, 0); err != nil {
		return err
	}
	if err := s.main.show(opt.scale); err != nil {
		return err
	}
	return s.border.show(borderScale)
}

func (l *flagTextLayer) reshape(width, height, dx, dy, dz float32) error {
	ref, err := l.text.PlateGeometry()
	if err != nil {
		return err
	}
	if !ref.IsNull() && ref != l.plate.Borrow() {
		if err = l.plate.Set(ref); err != nil {
			return err
		}
		tree, id, err := ref.Resolve()
		if err != nil {
			return err
		}
		local, err := tree.Local(id)
		if err != nil {
			return err
		}
		for i := range 3 {
			local.Rotation[i] *= width
			local.Rotation[3+i] *= height
		}
		local.Translation[0] += dx
		local.Translation[1] += dy
		local.Translation[2] += dz
		if err = tree.SetLocal(id, local); err != nil {
			return err
		}
	}
	tree, id, err := l.node.Borrow().Resolve()
	if err != nil {
		return err
	}
	if err = tree.PrepareUnitProperties(id); err != nil {
		return err
	}

	return tree.RefreshLightScopes(id)
}

func (l *flagTextLayer) show(scale float32) error {
	tree, id, err := l.node.Borrow().Resolve()
	if err != nil {
		return err
	}
	local, err := tree.Local(id)
	if err != nil {
		return err
	}
	local.Scale = scale
	if err = tree.SetLocal(id, local); err != nil {
		return err
	}
	return tree.Hide(id, scale == 0)
}

func (w *WorldFlagCurrentOwner) releaseStack() error {
	if w.stack == nil {
		return nil
	}
	for _, layer := range []*flagTextLayer{&w.stack.border, &w.stack.main} {
		if err := layer.text.Destroy(); err != nil {
			return err
		}
		if err := layer.plate.Clear(); err != nil {
			return err
		}
		if layer.attached {
			tree, id, err := layer.node.Borrow().Resolve()
			if err != nil {
				return err
			}
			if err = tree.Detach(id); err != nil {
				return err
			}
			layer.attached = false
		}
		if err := layer.node.Clear(); err != nil {
			return err
		}
	}
	if err := w.stack.parent.Clear(); err != nil {
		return err
	}
	w.stack = nil
	return nil
}
