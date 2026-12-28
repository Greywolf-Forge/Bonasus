//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "world_flag.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func (f *worldFlagRecord) ready(p gamecore.Provider) (bool, error) {
	if err := f.check(); err != nil {
		return false, err
	}
	h := f.host
	city, bare := h.cityScreen, h.bareMapMode()
	look, err := h.currentCameraPreviousLook()
	if err != nil {
		return false, err
	}
	mode, err := h.currentDetailMode()
	if err != nil {
		return false, err
	}
	if bare || city {
		return false, nil
	}
	var fighting C.int
	var failure C.x5_failure
	if C.x5_flag_plot_fighting(p.Handle, p.Base, f.plot, &fighting, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return false, err
	}
	return fighting == 0 && look != 3 && mode != 1, nil
}

func (h *services) flagHovered(p gamecore.Provider, f *worldFlagRecord) (bool, error) {
	value, err := h.currentHoveredEntity()
	if err != nil {
		return false, err
	}
	if value.flag == f {
		return true, nil
	}

	binding, err := h.hoveredUnitBinding(value)
	if err != nil {
		return false, err
	}
	if binding == nil {
		return false, nil
	}
	if binding.sdk == 0 {
		return false, errors.New("Flag hover UnitEntity lost its physical SDK Unit")
	}
	var matched C.int
	var failure C.x5_failure
	if C.x5_flag_hover_unit_matches(p.Handle, p.Base, unsafe.Pointer(binding.sdk), f.plot, C.int(f.state.Appearance.Player), &matched, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return matched != 0, Check(p)
}

func (h *services) poseWorldFlag(p gamecore.Provider, f *worldFlagRecord) (err error) {
	if err = f.check(); err != nil {
		return err
	}
	defer func() { err = f.failed("flag: update pose", err) }()
	ready, err := f.ready(p)
	if err != nil {
		return err
	}
	hidden, err := f.current.RootHidden()
	if err != nil {
		return err
	}
	if hidden == ready {
		ready, err = f.ready(p)
		if err != nil {
			return err
		}
		if err = f.current.SetRootHidden(!ready); err != nil {
			return err
		}
	}
	coinTime := f.current.Fields().PoseTime
	ready, err = f.ready(p)
	if err != nil {
		return err
	}
	if ready {
		hovered, e := h.flagHovered(p, f)
		if e != nil {
			return e
		}
		selected := f.current.Fields().Flags&0x80 != 0
		selectionGlow := false
		if selected {
			city, e := (citySelection{p: p, host: h}).head()
			if e != nil {
				return e
			}
			selectionGlow = city.ptr == nil
		}
		if selectionGlow || hovered {
			if err = f.current.SetGlowHidden(false); err != nil {
				return err
			}
			alpha, e := h.flagHighlightAlpha(selectionGlow, hovered)
			if e != nil {
				return e
			}
			if err = f.current.ApplyGlowAlpha(alpha); err != nil {
				return err
			}
		} else {
			if err = f.current.SetGlowHidden(true); err != nil {
				return err
			}
		}
		hidden, err = f.current.RootHidden()
		if err != nil {
			return err
		}
		if hidden {
			if err = f.current.SetRootHidden(false); err != nil {
				return err
			}
		}
	} else {
		hidden, err = f.current.RootHidden()
		if err != nil {
			return err
		}
		if !hidden {
			if err = f.current.SetRootHidden(true); err != nil {
				return err
			}
		}
	}
	return f.current.PoseWith(coinTime, func() (bool, error) { return h.plotAnimationDisabled, nil }, func() (float32, error) {
		if h.unitFrame.detailManager == nil || !h.unitFrame.detailManager.faderObserved {
			return 0, errors.New("flag: FLAG_SCALE is unavailable")
		}
		return h.unitFrame.detailManager.flagScale, nil
	})
}
