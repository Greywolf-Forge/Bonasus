//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "world_builder.h"
#include "selection.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"fmt"
)

type BuilderPhase uint8

const (
	OpenBuilder BuilderPhase = iota
	FillMapBrushes
	CloseBuilder
)

func BindBuilderUI(p gamecore.Provider, receiver func(BuilderPhase, bool) error, mouse func(ScreenMouse, bool, bool, bool) (bool, error)) error {
	if e := Check(p); e != nil {
		return e
	}
	h := activeClient.Load().host
	if h.builderUI != nil || receiver == nil || mouse == nil {
		return errors.New("invalid WorldBuilder presentation owner")
	}
	h.builderUI = receiver
	h.screenMouse = mouse
	return nil
}
func builderSDK(p gamecore.Provider, op C.int) (bool, error) {
	var value C.int
	var f C.x5_failure
	if C.x5_builder_sdk_v1(p.Handle, p.Base, op, &value, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	return value != 0, Check(p)
}

//export x5_builder
func x5_builder(token C.uintptr_t, op, on C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	p := activeClient.Load().provider
	var e error
	if op == C.X5_WB_SET_ADVANCED {
		active := on != 0
		if h.advancedStart == active {
			return 1
		}
		h.advancedStart = active
		_, e = builderSDK(p, C.X5_WB_COLOR_PLOTS)
		if e == nil && !h.advancedStart {
			h.setShowInterface(InterfaceShow)
		}
	} else if op == C.X5_WB_TOGGLE {
		e = h.changeWorldBuilder(p, token, on != 0)
	} else {
		e = errors.New("unknown WorldBuilder action")
	}
	if e != nil {
		h.fail(e)
		return 0
	}
	return 1
}
func (h *services) changeWorldBuilder(p gamecore.Provider, token C.uintptr_t, on bool) error {
	if on {
		allowed, e := builderSDK(p, C.X5_WB_CAN_OPEN)
		if e != nil {
			return e
		}
		if !allowed && !h.advancedStart {
			return nil
		}
	}

	prev := h.worldBuilder
	next := on && !prev
	if next != prev {
		clearSelection := func() error {
			if h.selectedCities.len() != 0 {
				if e := (citySelection{p, h}).clear(); e != nil {
					return e
				}
			}
			x5_selection_call(token, C.X5_S_CLEAR, nil, 0)
			return Check(p)
		}
		if !on {
			if e := clearSelection(); e != nil {
				return e
			}
		}
		h.worldBuilder = next
		if _, e := builderSDK(p, C.X5_WB_DEBUG_CACHE); e != nil {
			return e
		}
		if on {
			if e := clearSelection(); e != nil {
				return e
			}
		}

		if h.builderUI == nil {
			return errors.New("WorldBuilder requires active GFC tools")
		}
		if next {
			if e := h.builderUI(OpenBuilder, h.advancedStart); e != nil {
				return e
			}
			if e := h.callBuilder(p, "showWorldBuilderScreen"); e != nil {
				return e
			}
			if e := h.builderUI(FillMapBrushes, h.advancedStart); e != nil {
				return e
			}
			if e := h.callBuilder(p, "WorldBuilderNormalPlayerTabModeCB"); e != nil {
				return e
			}
			if h.advancedStart {
				h.setShowInterface(InterfaceAdvancedStart)
			} else {
				h.setShowInterface(InterfaceMinimapOnly)
			}
			debug, e := builderSDK(p, C.X5_WB_DEBUG_GET)
			if e != nil {
				return e
			}
			if debug || !h.advancedStart {
				h.savedBuilderDebug = debug
				if !debug {
					if _, e = builderSDK(p, C.X5_WB_DEBUG_TOGGLE); e != nil {
						return e
					}
				}
			}
		} else {
			if e := h.callBuilder(p, "hideWorldBuilderScreen"); e != nil {
				return e
			}
			if e := h.builderUI(CloseBuilder, h.advancedStart); e != nil {
				return e
			}
			if !h.advancedStart {
				h.setShowInterface(InterfaceShow)
			}
			if !h.savedBuilderDebug && !h.advancedStart {
				if _, e := builderSDK(p, C.X5_WB_DEBUG_TOGGLE); e != nil {
					return e
				}
			}
		}
	}
	if !on && h.advancedStart {
		if _, e := builderSDK(p, C.X5_WB_EXIT_MESSAGE); e != nil {
			return e
		}
		h.setDirty(27, true)
	}
	return nil
}

func (h *services) callBuilder(p gamecore.Provider, method string) error {
	if h.python == nil {
		return errors.New("WorldBuilder requires the active application interpreter")
	}
	result, e := h.python.call("CvScreensInterface", method, nil, VoidCall)
	if e != nil {
		return e
	}
	if !result.Called {
		return fmt.Errorf("CvScreensInterface.%s was unavailable", method)
	}
	return Check(p)
}

const firstBuilderWidget int32 = 0x2a

var builderWidgetCalls = [...]string{
	"WorldBuilderAllPlotsCB", "WorldBuilderLandmarkCB", "WorldBuilderEraseCB", "WorldBuilderExitCB",
	"WorldBuilderToggleUnitEditCB", "WorldBuilderToggleCityEditCB", "WorldBuilderNormalPlayerTabModeCB",
	"WorldBuilderNormalMapTabModeCB", "WorldBuilderRevealTabModeCB", "WorldBuilderDiplomacyModeCB",
	"WorldBuilderRevealAllCB", "WorldBuilderUnRevealAllCB",
}
