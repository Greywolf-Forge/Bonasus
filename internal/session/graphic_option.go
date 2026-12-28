//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "basic.h"
#include "graphic_option.h"
#include "turn_entry.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
)

func ChangeGraphicOption(p gamecore.Provider, index int, value bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if index < 0 || index >= len(h.graphicsPreferences) {
		return fmt.Errorf("graphic option %d outside active catalog of %d", index, len(h.graphicsPreferences))
	}
	h.graphicsPreferences[index] = value
	switch index {
	case 8:
		return h.changeFullscreenPreference(value)
	case 1:
		h.setDirty(21, true)
	case 2:
		h.setDirty(20, true)
	case 12:
		h.setDirty(27, true)
	case 4:
		var fail C.x5_failure
		if C.x5_option_update_glow(p.Handle, p.Base, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		return Check(p)
	}
	return nil
}

func ResetGraphicsOptions(p gamecore.Provider, profile *userprofile.Profile) error {
	if err := Check(p); err != nil {
		return err
	}
	if profile == nil {
		return errors.New("graphics reset requires an active user profile")
	}
	h := activeClient.Load().host
	var counts [2]C.int32_t
	var failure C.x5_failure
	if C.x5_option_counts_v1(p.Handle, p.Base, &counts[0], &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if int(counts[1]) != len(h.graphicsPreferences) {
		return errors.New("selected profile does not match active SDK graphic option count")
	}
	for i := range h.graphicsPreferences {
		var value C.int
		if C.x5_graphic_option_default_v1(p.Handle, p.Base, C.int(i), &value, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		if err := ChangeGraphicOption(p, i, value != 0); err != nil {
			return err
		}
	}
	profile.GraphicsLevel = 1
	profile.Render = userprofile.DefaultRenderQuality
	profile.Globe = 1
	profile.AA = 0
	profile.Movie = 1
	profile.MainMenu = 0
	h.graphicsLevel = &profile.GraphicsLevel
	if err := BindRenderQuality(p, profile.Render); err != nil {
		return err
	}
	h.plots.renderQuality = &profile.Render
	return nil
}
