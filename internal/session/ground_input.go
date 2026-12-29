//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "ground_input.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"errors"
)

type GroundProjection = presentation.MapProjection

type GroundKey struct {
	Token                  string
	Down, Alt, Shift, Ctrl bool
	X, Y                   int
	View                   GroundProjection
}

type InterfaceKey struct {
	InputType              int32
	Down, Alt, Shift, Ctrl bool
	X, Y                   int
	View                   GroundProjection
}

//export x5_project_ground
func x5_project_ground(token C.uintptr_t, x, y C.int, hit *C.x5_ground_hit) C.int {
	h := mapOwner(token)
	if h == nil || h.keyProjection == nil || hit == nil {
		return -1
	}
	p := h.keyProjection
	if p.Width <= 0 || p.Height <= 0 || (p.Perspective == nil && p.Scale <= 0) {
		return -1
	}
	if x < 0 || y < 0 || int(x) >= p.ClientW || int(y) >= p.ClientH {
		return 0
	}
	*hit = C.x5_ground_hit{width: C.int(p.Width), height: C.int(p.Height)}
	if p.Perspective == nil {
		fx, fy, _, _, inside := p.GridAt(float32(x), float32(y))
		if !inside {
			return 0
		}
		hit.grid_x, hit.grid_y = C.float(fx), C.float(float32(p.Height)-fy)
	} else if p.Landscape == nil {
		return 0
	}

	if p.Landscape == nil && h.windowLandscapeUnavailable != "" {
		return 0
	}
	if land := p.Landscape; land != nil {
		eye, direction, ok := p.GroundRay(float32(x), float32(y), land.PlotSize())
		if !ok {
			return 0
		}
		point, err := land.InputPoint(eye, direction)
		if err != nil {
			h.fail(err)
			return -1
		}
		hit.has_point = 1
		for axis, value := range point {
			hit.point[axis] = C.float(value)
		}
	}
	return 1
}

func HandleGroundKey(p gamecore.Provider, k GroundKey) (KeyAction, error) {
	r, e := HandleInterfaceKey(p, k, nil)
	return *r, e
}

func HandleInterfaceKey(p gamecore.Provider, k GroundKey, screens func(int) (bool, error)) (*KeyAction, error) {
	h, e := interfaceKeyOwner(p)
	if e != nil {
		return &KeyAction{Key: -1, Index: -1}, e
	}
	code, e := keyCode(p, k.Token)
	if e != nil {
		return &KeyAction{Key: -1, Index: -1}, e
	}
	return dispatchInterfaceKey(p, h, InterfaceKey{
		InputType: int32(code), Down: k.Down, Alt: k.Alt, Shift: k.Shift, Ctrl: k.Ctrl,
		X: k.X, Y: k.Y, View: k.View,
	}, screens)
}

func HandleInterfaceInput(p gamecore.Provider, k InterfaceKey, screens func(int) (bool, error)) (*KeyAction, error) {
	h, err := interfaceKeyOwner(p)
	if err != nil {
		return &KeyAction{Key: -1, Index: -1}, err
	}
	return dispatchInterfaceKey(p, h, k, screens)
}

func HandleConversationKey(p gamecore.Provider, k GroundKey, screens func(int) (bool, error), leave func() error) (*KeyAction, error) {
	v := &KeyAction{Key: -1, Index: -1}
	h, e := interfaceKeyOwner(p)
	if e != nil {
		return v, e
	}
	code, e := keyCode(p, k.Token)
	if e != nil || code < 0 {
		return v, e
	}
	v.Key = int(code)
	defer h.useGroundEvent(GroundHover{X: k.X, Y: k.Y, View: k.View, Active: true})()
	defer h.input.useEventModifiers(k.Alt, k.Ctrl, k.Shift)()
	if code == 1 {
		v.Consumed = true
		return v, leave()
	}
	if v.Consumed, e = screens(int(code)); v.Consumed || e != nil {
		return v, e
	}
	return h.dispatchHotkey(p, int32(code), k.Alt, k.Shift, k.Ctrl, true)
}

func interfaceKeyOwner(p gamecore.Provider) (*services, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if h.keyProjection != nil || h.input == nil {
		return nil, errors.New("ground keyboard requires an independent input owner")
	}
	return h, nil
}

func dispatchInterfaceKey(p gamecore.Provider, h *services, k InterfaceKey, screens func(int) (bool, error)) (*KeyAction, error) {
	code := C.int(k.InputType)
	v := &KeyAction{Key: int(code), Index: -1}
	var e error
	if code < 0 {
		return v, nil
	}
	defer h.useGroundEvent(GroundHover{X: k.X, Y: k.Y, View: k.View, Active: true})()
	defer h.input.useEventModifiers(k.Alt, k.Ctrl, k.Shift)()
	if screens != nil {
		v.Consumed, e = screens(int(code))
		if v.Consumed || e != nil {
			return v, e
		}
	}

	if k.Down && h.loadingInterface {
		v.Consumed = true
		return v, nil
	}
	event := C.int(7)
	if k.Down {
		event = 6
	}
	var consumed C.int
	var f C.x5_failure
	if C.x5_report_key(p.Handle, p.Base, event, code, C.int(k.X), C.int(k.Y), &consumed, &f) == 0 {
		return v, errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(p); e != nil {
		return v, e
	}
	v.Consumed = consumed != 0
	if !k.Down || v.Consumed {
		return v, nil
	}

	if h.interfaceVisibilityKey(k) {
		v.Consumed = true
		return v, nil
	}

	if k.InputType == 44 || k.InputType == 90 {
		cities := citySelection{p: p, host: h}
		head, err := cities.head()
		if err != nil {
			return v, err
		}
		if head.ptr != nil {
			v.Consumed = true
			return v, cities.clear()
		}
	}
	if k.InputType == 98 {
		v.Consumed = true
		return v, h.pauseKey(p, k.Shift, v)
	}

	if k.InputType == 13 && k.Ctrl && k.Shift {
		interval, _ := h.catalog.AutoSaveSettings()
		v.Consumed = true
		return v, h.toggleAutoSave(p, interval)
	}

	if k.InputType == 1 {
		if h.pointer.flyout.view != nil {
			h.pointer.flyout.close()
			v.Consumed = true
			return v, nil
		}
		if h.pointer.mode != 0 {
			return v, h.setMode(p, 0)
		}
		var choice C.int
		if C.x5_escape_prefix(p.Handle, p.Base, &choice, &f) == 0 {
			return v, errors.New(C.GoString(&f.text[0]))
		}
		if e = Check(p); e != nil {
			return v, e
		}
		switch choice {
		case 1:
			return v, nil
		case 2:
			v.CloseScreenGroup = true
			return v, nil
		}
		if h.pointer.gotoPlot != nil {
			return v, h.changeGoto(p, nil)
		}
		if !h.worldBuilder {
			v.OpenMenu = true
		}
		return v, nil
	}

	if (k.InputType == 102 || k.InputType == 103) && h.cityScreen {
		v.Consumed = true
		return v, h.dispatchCityArrow(p, v, k.InputType == 103)
	}
	if direction, ok := keypadDirection(k.InputType); ok {
		v.Consumed = true
		return v, h.invokeKey(p, v, func() error { return h.dispatchDirection(p, k, direction) })
	}
	if digit, ok := numberKey(k); ok {
		v.Consumed = true
		return v, h.dispatchNumberKey(p, v, digit, k.Ctrl)
	}
	return h.dispatchHotkey(p, int32(code), k.Alt, k.Shift, k.Ctrl, false)
}
