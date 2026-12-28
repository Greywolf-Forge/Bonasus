package theme

import (
	"fmt"
	"slices"
)

func (s Style) BitmapLayers(key string) ([]PanelLayer, error) {
	if s.registry == nil {
		return nil, fmt.Errorf("style %q has no active theme", s.Name)
	}
	slots, err := s.registry.layerSlots(property{s.Name, key}, map[property]bool{})
	if err != nil {
		return nil, err
	}
	layers, _, err := s.paintedSlots(slots)
	return layers, err
}

func (s Style) paintedSlots(slots []value) ([]PanelLayer, bool, error) {
	var layers []PanelLayer
	last := false
	for i, slot := range slots {
		layer, draw, err := s.embeddedLayer(slot)
		if err != nil {
			return nil, false, err
		}
		if !draw {
			continue
		}
		layers = append(layers, layer)
		last = i == len(slots)-1
	}
	return layers, last, nil
}

func (s Style) embeddedLayer(slot value) (PanelLayer, bool, error) {
	if len(slot.fields) == 0 {
		return PanelLayer{}, false, nil
	}
	draw, err := embeddedBitmapSlot(slot)
	if err != nil || !draw {
		return PanelLayer{}, false, err
	}
	if _, layout := slot.fields["LayerFlags"]; !layout {
		layer, err := s.registry.panelLayer(s.Name, slot)
		return layer, err == nil, err
	}
	layer, err := s.registry.bitmapPaint(s.Name, slot)
	return layer, err == nil && (layer.Path != "" || layer.Center == BitmapFill), err
}

type ProgressPaint struct {
	Inner, Border                  []PanelLayer
	Primitive, Outline, FactorLast bool
}

func (s Style) ProgressLayers(disabled bool) (ProgressPaint, error) {
	p := ProgressPaint{Primitive: true, Outline: true}
	if s.registry == nil {
		return p, nil
	}
	s.Name = ""
	const prefix = "SF_CtrlTheme_Civ4_Control_Progress_"
	skin := func(key string) (slots []value, present bool, err error) {
		_, ok, e := s.registry.find("", key)
		if e != nil || !ok {
			return nil, false, e
		}
		v, e := s.registry.resolve("", key)
		if e != nil {
			return nil, false, e
		}
		if v.kind == numberValue && v.name == "0" {
			return nil, false, nil
		}
		slots, e = s.registry.layerSlots(property{"", key}, map[property]bool{})
		return slots, true, e
	}
	slots, present, e := skin(prefix + "HInner_Default")
	if e != nil {
		return p, e
	}
	p.Outline = !present
	p.Primitive = len(slots) == 0
	p.Inner, p.FactorLast, e = s.paintedSlots(slots)
	if e != nil {
		return p, e
	}
	key := "HBorder_Default"
	if disabled {
		key = "HBorder_Disable"
	}
	slots, _, e = skin(prefix + key)
	if e != nil {
		return p, e
	}
	p.Border, _, e = s.paintedSlots(slots)
	return p, e
}

func (p PanelLayer) WithFactor(color [4]uint8) PanelLayer {
	for i := range color {
		if p.factorMask&(1<<i) != 0 {
			p.Modulate[i] = color[i]
		}
	}
	return p
}

func (r *Registry) layerSlots(ref property, active map[property]bool) ([]value, error) {
	if active[ref] {
		return nil, fmt.Errorf("cyclic bitmap skin inheritance at %s[%s]", ref.style, ref.name)
	}
	active[ref] = true
	defer delete(active, ref)
	v, err := r.resolve(ref.style, ref.name)
	if err != nil {
		return nil, err
	}
	if v.kind == numberValue && v.name == "0" {
		return nil, nil
	}
	if v.kind != skin {
		return nil, fmt.Errorf("%s is not a bitmap skin", ref.name)
	}
	var slots []value
	cursor := 0
	for _, part := range v.args {
		if parent, ok := part.fields["Inherit"]; ok {
			base := property{ref.style, parent.name}
			switch parent.kind {
			case symbolValue:
			case selection:
				base = property{parent.name, parent.args[0].name}
			default:
				return nil, fmt.Errorf("invalid parent of %s", ref.name)
			}
			slots, err = r.layerSlots(base, active)
			if err != nil {
				return nil, err
			}
			cursor = 0
			if len(part.fields) == 1 {
				continue
			}
		}
		if cursor == len(slots) {
			slots = append(slots, value{kind: layer, fields: map[string]value{}})
		}
		for field, raw := range part.fields {
			if field == "Inherit" {
				continue
			}
			v, err := r.evaluate(ref.style, raw)
			if err != nil {
				return nil, err
			}
			slots[cursor].fields[field] = v
		}
		cursor++
	}
	return slots, nil
}

func embeddedBitmapSlot(slot value) (bool, error) {
	raw, ok := slot.fields["LayerFlags"]
	if !ok {
		return true, nil
	}
	flags, e := atoms(raw, "GFlags")
	if e != nil {
		return false, e
	}
	if slices.Contains(flags, "GFC_BITMAPSKIN_NOTVISIBLE") {
		return false, nil
	}
	return slices.Contains(flags, "GFC_BITMAPSKIN_BACKCAPS_PARTIAL") || !slices.Contains(flags, "GFC_BITMAPSKIN_BACKCAPS_RECT") && !slices.Contains(flags, "GFC_BITMAPSKIN_BACKCAPS_REGION"), nil
}
