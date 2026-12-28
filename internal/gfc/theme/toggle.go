package theme

import (
	"errors"
	"fmt"
	"image"
	"maps"
)

func (s Style) ToggleImage(state string) (image.Point, []PanelLayer, error) {
	if s.registry == nil {
		return image.Point{}, nil, errors.New("toggle has no active theme")
	}
	renderer, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return image.Point{}, nil, err
	}
	if !ok || renderer.kind != symbolValue || renderer.name != "GFC_CtrlTheme_Bitmap_Control_Button_Renderer_ControlToggle" {
		return image.Point{}, nil, fmt.Errorf("%s does not register the toggle renderer", s.Name)
	}
	extent, err := s.buttonSize("Image")
	if err != nil {
		return image.Point{}, nil, err
	}
	size := image.Pt(int(extent[0]), int(extent[1]))
	slots, err := s.registry.layerSlots(property{s.Name, "GFC_CtrlTheme_Bitmap_Control_Button_Skin_Image_" + state}, map[property]bool{})
	if err != nil {
		return size, nil, err
	}
	for i, slot := range slots {
		center, defined := slot.fields["Center"]
		if !defined {
			continue
		}
		if _, full := slot.fields["Image"]; full {
			return size, nil, errors.New("mixed image and independent center in toggle skin")
		}

		slot.fields = maps.Clone(slot.fields)
		delete(slot.fields, "Center")
		slot.fields["Image"] = center
		slots[i] = slot
	}
	layers, _, err := s.paintedSlots(slots)
	return size, layers, err
}
