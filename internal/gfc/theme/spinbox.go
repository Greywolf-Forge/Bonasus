package theme

import "fmt"

type SpinBoxStyles struct {
	Root, Edit Style
	Face       FontFace
	Geometry   EditGeometry
	Arrows     [2]ScrollArrow
}

func (s Style) StandardSpinBox() (out SpinBoxStyles, err error) {
	if s.registry == nil {
		return out, fmt.Errorf("SpinBox requires the mounted theme")
	}
	root, err := s.registry.Lookup("SF_Control_StandardSpinBox_Style")
	if err != nil {
		return out, err
	}
	if root == nil {
		return out, fmt.Errorf("missing SF_Control_StandardSpinBox_Style")
	}
	out.Root = *root
	border, err := root.reference("SF_Control_SpinBox_StyleId_Border")
	if err != nil {
		return out, err
	}
	render, ok, err := border.registry.find(border.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return out, err
	}
	if !ok || render.name != "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty" {
		return out, fmt.Errorf("SpinBox nonempty root border %s is not qualified", border.Name)
	}
	out.Edit, err = root.reference("SF_Control_SpinBox_StyleId_Edit")
	if err != nil {
		return out, err
	}
	out.Face, err = out.Edit.EditFont()
	if err != nil {
		return out, err
	}
	out.Geometry, err = out.Edit.EditGeometry()
	if err != nil {
		return out, err
	}
	for i, name := range []string{"UpButton", "DownButton"} {
		a := &out.Arrows[i]
		a.Style, err = root.reference("SF_Control_SpinBox_StyleId_" + name)
		if err != nil {
			return out, err
		}
		a.Preferred, _, err = a.Style.emptyButtonQueries()
		if err != nil {
			return out, err
		}
		a.First, err = a.Style.buttonHoldDelay("First", 250)
		if err != nil {
			return out, err
		}
		a.Repeat, err = a.Style.buttonHoldDelay("Repeat", 90)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}
