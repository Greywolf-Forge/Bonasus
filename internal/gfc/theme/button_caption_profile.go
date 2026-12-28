package theme

import (
	"fmt"
	"strings"
)

func (s Style) SingleLineButtonCaption() error {
	if s.registry == nil {
		return fmt.Errorf("button caption has no active theme")
	}
	for _, field := range []struct{ key, ordinary string }{
		{"Multiline", "GFC_CF_BUTTON_MULTILINE_OFF"},
		{"Just", "GFC_CF_BUTTON_JUST_LEFT"},
		{"Crop", "GFC_CF_BUTTON_CROP_NONE"},
	} {
		flag, err := s.buttonFlag(field.key)
		if err != nil {
			return err
		}
		if flag != "" && flag != field.ordinary {
			return fmt.Errorf("%s caption %s=%s requires its source layout adapter", s.Name, field.key, flag)
		}
	}

	for _, state := range buttonStates {
		layer, err := s.ButtonImage(state, strings.HasSuffix(state, "Rollover"))
		if err != nil {
			return err
		}
		if layer != nil {
			return fmt.Errorf("%s caption has a theme image in %s", s.Name, state)
		}
	}
	return nil
}
