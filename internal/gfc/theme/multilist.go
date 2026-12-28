package theme

import "fmt"

type MultiListSkin struct {
	Present     bool
	Layers      []PanelLayer
	FactorLayer int
}

func (s Style) multiListSkin(role string) (out MultiListSkin, err error) {
	out.FactorLayer = -1
	if s.registry == nil {
		return out, fmt.Errorf("multi-list has no active theme")
	}
	key := "SF_CtrlTheme_Civ4_Control_MultiList_" + role + "_Skin"
	if _, ok, e := s.registry.find("", key); e != nil || !ok {
		return out, e
	}
	v, e := s.registry.resolve("", key)
	if e != nil {
		return out, e
	}
	if v.kind == numberValue && v.name == "0" {
		return out, nil
	}
	slots, e := s.registry.layerSlots(property{"", key}, map[property]bool{})
	if e != nil {
		return out, e
	}
	out.Present = true
	s.Name = ""
	for i, slot := range slots {
		layer, draw, e := s.embeddedLayer(slot)
		if e != nil {
			return out, e
		}
		if !draw {
			continue
		}
		if i == 0 {
			out.FactorLayer = len(out.Layers)
		}
		out.Layers = append(out.Layers, layer)
	}
	return out, nil
}

func multiListRole(imageWidth, cellWidth int32, suffix string) string {
	switch n := min(imageWidth, cellWidth); {
	case n <= 32:
		return "ItemThin" + suffix
	case n <= 64:
		return "Item" + suffix
	default:
		return "ItemBig" + suffix
	}
}

func (s Style) MultiListIdleLayers(imageWidth, cellWidth int32) (fill, border []PanelLayer, err error) {
	inner, err := s.multiListSkin("ItemFill")
	if err != nil {
		return nil, nil, err
	}
	outer, err := s.multiListSkin(multiListRole(imageWidth, cellWidth, "Border"))
	if err != nil {
		return nil, nil, err
	}
	if inner.FactorLayer >= 0 {
		inner.Layers[inner.FactorLayer] = inner.Layers[inner.FactorLayer].WithFactor([4]uint8{0, 0, 0, 38})
	}
	if outer.FactorLayer >= 0 {
		outer.Layers[outer.FactorLayer] = outer.Layers[outer.FactorLayer].WithFactor([4]uint8{87, 107, 144, 255})
	}
	return inner.Layers, outer.Layers, nil
}

func (s Style) MultiListDisabledSkin(imageWidth, cellWidth int32) (MultiListSkin, error) {
	return s.multiListSkin(multiListRole(imageWidth, cellWidth, "Fill"))
}

func (s Style) MultiListBorderGlow(imageWidth, cellWidth int32) (MultiListSkin, error) {
	return s.multiListSkin(multiListRole(imageWidth, cellWidth, "BorderGlow"))
}

func (s Style) MultiListPulseSkins(imageWidth, cellWidth int32) (border, fill MultiListSkin, err error) {
	border, err = s.MultiListBorderGlow(imageWidth, cellWidth)
	if err != nil {
		return border, fill, err
	}
	role := "ItemFillGlow"
	if min(imageWidth, cellWidth) > 64 {
		role = "ItemBigFillGlow"
	}
	fill, err = s.multiListSkin(role)
	return
}
