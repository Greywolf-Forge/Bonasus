//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "interface_entity_query.h"
#include "selection.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type InterfacePointerMotion struct {
	Hover       GroundHover
	GUIHit      bool
	HeldButtons uint32
}

type InterfacePointerMotionReceiver interface {
	NonMainScreenPointerBlocked() (bool, error)
	FocusInterfaceGraphicsRoot() error
}

type interfaceThroneSource struct{ visible bool }
type interfacePointerSource struct {
	engineKnown      bool
	throne           *interfaceThroneSource
	interfaceKnown   bool
	grip63, drag35   bool
	cursorLocation34 bool
	point98          [2]float32
	pointerA0        uint32
}

func (s *interfacePointerSource) constructEngine() {
	if !s.engineKnown {
		s.throne, s.engineKnown = nil, true
	}
}
func (s *interfacePointerSource) constructThrone() error {
	if !s.engineKnown || s.throne != nil {
		return errors.New("pointer manager is already initialized")
	}
	s.throne = &interfaceThroneSource{visible: false}
	return nil
}
func (s *interfacePointerSource) resetInterface() {
	s.cursorLocation34 = false
	s.grip63, s.drag35, s.interfaceKnown = false, false, true
}
func (s *interfacePointerSource) begin(x, y int) error {
	if !s.engineKnown || !s.interfaceKnown {
		return errors.New("pointer motion requires initialized engine and interface state")
	}
	if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 {
		return errors.New("pointer coordinates exceed the signed 32-bit range")
	}
	if s.throne != nil && s.throne.visible {
		return &nap.UnsupportedCurrent{Operation: "throne input has no pointer handler"}
	}
	s.point98[0] = float32(int32(x))
	s.pointerA0 = 0
	s.point98[1] = float32(int32(y))
	return nil
}

func (st *pointerState) motionNeedsCapture(m InterfacePointerMotion, before presentation.InterfaceEntityHover[interfaceEntityIdentity], target unsafe.Pointer) bool {
	return m.GUIHit || m.HeldButtons != 0 || st.mode != 0 || st.leftOrder ||
		st.entityHover != before || (target != nil && target != st.mousePlot)
}

func HandleInterfacePointerMotion(p gamecore.Provider, motion InterfacePointerMotion, receiver InterfacePointerMotionReceiver) (bool, error) {
	capture := true
	err := handleInterfacePointerMotion(p, motion, receiver, &capture)
	return capture, err
}

func handleInterfacePointerMotion(p gamecore.Provider, motion InterfacePointerMotion, receiver InterfacePointerMotionReceiver, capture *bool) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if receiver == nil || h.input == nil || h.pointer.eventHover != nil || h.keyProjection != nil || h.pointer.entityQueryPending != nil {
		return errors.New("pointer handler is unavailable or already active")
	}
	if motion.HeldButtons&^3 != 0 {
		return errors.New("unsupported pointer button state")
	}
	if err := h.pointer.motionSource.begin(motion.Hover.X, motion.Hover.Y); err != nil {
		return err
	}
	defer h.useGroundEvent(motion.Hover)()
	previousButtons := h.input.eventButtons
	h.input.eventButtons = 1<<31 | motion.HeldButtons
	defer func() { h.input.eventButtons = previousButtons }()
	blocked, err := receiver.NonMainScreenPointerBlocked()
	if err != nil {
		return err
	}
	if err := Check(p); err != nil {
		return err
	}
	if blocked {
		return nil
	}
	st := &h.pointer
	if st.motionSource.grip63 {
		return &nap.UnsupportedCurrent{Operation: "camera grip has no motion handler"}
	}
	if motion.GUIHit || st.mode != 0 {
		if err := h.clearHoveredEntity(); err != nil {
			return err
		}
		if motion.GUIHit {
			if err := h.setMousePlot(nil); err != nil {
				return err
			}
			if err := h.changeGoto(p, nil); err != nil {
				return err
			}
		}
	}
	if st.mode == 0 && st.motionSource.drag35 {
		detail, err := h.currentDetailMode()
		if err != nil {
			return err
		}
		if detail == 8 {
			return &nap.UnsupportedCurrent{Operation: "globe drag has no motion handler"}
		}
	}
	if st.mode == 4 {
		tool, err := h.globeLayers.strategyTool()
		if err != nil {
			return err
		}
		if tool == strategyNewLine && h.lines.drawing {
			if motion.HeldButtons&1 == 0 {
				h.lines.finish()
			} else if motion.Hover.Active && !motion.GUIHit {
				if err := h.strokePoint(p, motion.Hover.View, motion.Hover.X, motion.Hover.Y, false); err != nil {
					return err
				}
			}
		}
	}

	level, err := h.effectiveGameLevel(p.Handle, p.Base)
	if err != nil {
		return err
	}

	if level > 0 && st.motionSource.cursorLocation34 {
		return &nap.UnsupportedCurrent{Operation: "cursor location text has no destination"}
	}
	focused, err := InterfaceFocused(p)
	if err != nil {
		return err
	}
	if focused && !h.cityScreen {
		return nil
	}
	if !motion.GUIHit {
		if err := receiver.FocusInterfaceGraphicsRoot(); err != nil {
			return err
		}
		if err := Check(p); err != nil {
			return err
		}
	}
	if h.landscape == nil || motion.GUIHit {
		return nil
	}
	detail, err := h.currentDetailMode()
	if err != nil {
		return err
	}
	if detail == 8 {
		return nil
	}
	before := st.entityHover
	sample := h.currentHover()
	if err := h.applyEntityHoverQuery(p, sample); err != nil {
		return err
	}
	target, err := h.pickHover(p, sample)
	if err != nil {
		return err
	}
	needsCapture := st.motionNeedsCapture(motion, before, target)
	if target != nil {
		if err := h.setMousePlot(target); err != nil {
			return err
		}
	}
	st.mouseProjection = sample
	gotoRequested := st.mode == 0 && st.leftOrder
	if st.mode == 0 && !gotoRequested && h.input.buttonMask()&2 != 0 {
		var enabled C.int32_t
		var failure C.x5_failure
		if err := nativePointerResult(p, C.x5_interface_pointer_right_menu(p.Handle, p.Base, &enabled, &failure), &failure); err != nil {
			return err
		}
		gotoRequested = enabled == 0
	}
	if !gotoRequested {
		var tracks C.int32_t
		var failure C.x5_failure
		if err := nativePointerResult(p, C.x5_interface_pointer_goto_mode(p.Handle, p.Base, C.int32_t(st.mode), &tracks, &failure), &failure); err != nil {
			return err
		}
		gotoRequested = tracks != 0
	}
	if !gotoRequested {
		*capture = needsCapture
	} else {
		city, err := (citySelection{p: p, host: h}).head()
		if err != nil {
			return err
		}
		if city.ptr == nil {
			if h.group == nil {
				return errors.New("pointer motion lost its selection list")
			}
			head, err := nativeSelection(p, h.group, C.X5_N_HEAD, nil, 0)
			if err != nil {
				return err
			}
			if head.ptr != nil {
				if err := h.changeGoto(p, target); err != nil {
					return err
				}
			}
		}
	}
	return Check(p)
}
