//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
#include <stdlib.h>
int x5_screen_notify_v1(struct x5_python*,const int32_t*,const char*,int32_t*,x5_python_failure*);
int x5_screen_link_v1(struct x5_python*,const char*,size_t,x5_python_failure*);
int x5_screen_closed_v1(struct x5_python*,int32_t,int,x5_python_failure*);
int x5_python_gfc_dispatch_v3(struct x5_python*,const char*,const char*,const char*,int,int32_t,double,const char*,size_t,x5_python_failure*);
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
	"errors"
	"strconv"
	"strings"
	"unsafe"
)

func (r *Runtime) Dispatch(input gfc.Input) (action gfc.Invocation, err error) {
	if e := r.ready(); e != nil {
		return action, e
	}
	if r.tabs == nil {
		return action, errors.New("Python has no GFC owner")
	}
	if m := input.Pointer; m.Present {
		restore, e := session.UsePointerModifiers(r.provider, m.Alt, m.Ctrl, m.Shift)
		if e != nil {
			return action, e
		}
		if restore != nil {
			defer restore()
		}
	}
	err = r.uiCall(func() error {
		var e error
		if input.PrivateScene != nil {
			var result gfc.PrivateScenePointerResult
			action.Kind = "PrivateScenePointer"
			action.Screen, result, e = r.tabs.PrivateSceneInput(input)
			action.PrivateScene = &result
			if e != nil || action.Screen == nil {
				return e
			}
			action.Kind = "ScreenButton"
			return r.screenButton(input, action.Screen)
		}
		if key := input.Key; key != nil {
			if !r.tabs.Snapshot().SameKeyGroup(input.Frame) {
				return gfc.ErrRetiredScreenInput
			}
			action.Kind = "ScreenKey"
			code, err := session.ScreenKeyCode(r.provider, key.Token)
			if err != nil || code < 0 {
				return err
			}
			_, err = r.DispatchScreenKey(code, session.GroundKey{Token: key.Token, Down: key.Down, Alt: key.Alt, Ctrl: key.Ctrl, Shift: key.Shift})
			return err
		}
		if gesture := input.Minimap; gesture != nil {
			id, source, err := r.tabs.MinimapInput(input)
			if err != nil {
				return err
			}
			action.Kind = "Minimap"
			if gesture.Drag || source.Mode != 2 {
				if !gesture.Drag {
					if err = r.Import("CvScreensInterface"); err != nil {
						return err
					}
					if err = r.invokeMember("CvScreensInterface", "minimapClicked", []int64{int64(id)}, true, nil); err != nil {
						return err
					}
				}
				if !source.External {
					if err = session.LookAtMinimap(r.provider, source, *gesture); err != nil {
						return err
					}
				}
			}
			if !gesture.Drag {
				return session.PlayScreenSound(r.provider, "AS2D_IF_MINIMAPCLICK")
			}
			return nil
		}
		if input.MovieCause != 0 {
			action.Kind = "MovieDone"
			action.Screen, e = r.tabs.MovieInput(input)
			if e != nil || action.Screen == nil {
				return e
			}
			return r.notifyMovieDone(action.Screen.ID)
		}
		if input.IsScreen() {
			action.Kind = "ScreenButton"
			if input.IsScreenEdit() {
				action.Kind = "ScreenEdit"
			}
			action.Screen, e = r.tabs.ScreenInput(input)
			if e != nil {
				return e
			}
			if action.Screen == nil {
				return nil
			}
			if action.Screen.Link != nil {
				action.Kind = "ScreenLink"
				return r.screenLink(action.Screen)
			}
			return r.screenButton(input, action.Screen)
		}
		if input.Cell != nil {
			method, args, e := r.tabs.AcceptBrush(input)
			if e != nil {
				return e
			}
			action.Kind = "ToolPalette"
			if method == "" {
				if input.Control == -1 {
					return session.PlayScreenSound(r.provider, "AS2D_IF_TABPRESS")
				}
				return nil
			}
			if err := session.PlayScreenSound(r.provider, "AS2D_IF_MULTIBUTTONCLICK"); err != nil {
				return err
			}
			action.Callback = gfc.Callback{Module: "CvScreensInterface", Function: method}
			return r.invokeMember(action.Callback.Module, method, args, true, nil)
		}
		action, e = r.tabs.AcceptInput(input)
		if e != nil {
			return e
		}
		if err := session.PlayScreenSound(r.provider, tabSound(action)); err != nil {
			return err
		}
		if action.Kind == "TabItem" || action.Kind == "WindowClose" || action.Kind == "WindowPlace" || action.Kind == "WindowCollapse" {
			return nil
		}
		if e = r.Import(action.Callback.Module); e != nil {
			return e
		}
		module, name, payload := C.CString(action.Callback.Module), C.CString(action.Callback.Function), C.CString(action.Callback.Payload)
		defer C.free(unsafe.Pointer(module))
		defer C.free(unsafe.Pointer(name))
		defer C.free(unsafe.Pointer(payload))
		var shape C.int = C.X5_TAB_ID
		switch {
		case action.Kind == "Spinner":
			shape = C.X5_TAB_FLOAT_ID
		case action.Kind == "SectionButton":
			shape = C.X5_TAB_SECTION_ID
		case action.Section:
			shape = C.X5_TAB_SECTION_VALUE_ID
		case action.Kind != "Button":
			shape = C.X5_TAB_VALUE_ID
		}
		var edit *C.char
		if action.Kind == "Edit" {
			edit = C.CString(action.Text)
			defer C.free(unsafe.Pointer(edit))
		}
		var failure C.x5_python_failure
		ok := C.x5_python_gfc_dispatch_v3(r.handle, module, name, payload, shape, C.int32_t(action.Value), C.double(action.SpinValue), edit, C.size_t(len(action.Text)), &failure)
		return r.finishCall(ok, &failure)
	})
	return action, err
}

func tabSound(action gfc.Invocation) string {
	switch action.Kind {
	case "TabItem":
		if action.PageChanged {
			return "AS2D_IF_TABPRESS"
		}
	case "Button", "SectionButton", "HSlider", "VSlider":
		return "AS2D_IF_SELECT"
	case "CheckBox":
		return "AS2D_IF_CHECKBOX"
	case "RadioButton":
		return "AS2D_IF_RADIOBUTTON"
	}
	return ""
}

func screenSound(event *gfc.ScreenEvent) string {
	switch {
	case event.Toggle != nil && *event.Toggle:
		return "AS2D_IF_TOGGLEON"
	case event.Toggle != nil:
		return "AS2D_IF_TOGGLEOFF"
	case event.Alternate:
		return ""
	}
	return "AS2D_IF_SELECT"
}

func screenInputName(name string) (string, int32, error) {
	n := strings.IndexAny(name, "0123456789")
	if n < 0 {
		return name, 0, nil
	}
	end := n
	for end < len(name) && name[end] >= '0' && name[end] <= '9' {
		end++
	}
	index, err := strconv.ParseInt(name[n:end], 10, 32)
	return name[:n], int32(index), err
}

func (r *Runtime) sendScreenInput(name string, fields [15]C.int32_t) (int32, error) {
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var result C.int32_t
	var failure C.x5_python_failure
	err := r.finishCall(C.x5_screen_notify_v1(r.handle, &fields[0], key, &result, &failure), &failure)
	return int32(result), err
}

func (r *Runtime) notifyScreenCursor(code, screen int32, control string) error {
	name, index, err := screenInputName(control)
	if err != nil {
		return err
	}
	return r.uiCall(func() error {
		fields := [15]C.int32_t{0: C.int32_t(code), 3: C.int32_t(index), 4: C.int32_t(screen)}
		_, err := r.sendScreenInput(name, fields)
		return err
	})
}

func (r *Runtime) screenButton(input gfc.Input, event *gfc.ScreenEvent) error {
	name, index, err := screenInputName(event.Name)
	if err != nil {
		return err
	}
	a := event.Action
	fields := [15]C.int32_t{2: 0x4000, 3: C.int32_t(index), 4: C.int32_t(event.ID), 11: C.int32_t(a.Type), 12: C.int32_t(a.Data1), 13: C.int32_t(a.Data2)}
	if event.Cell == nil && event.Alternate {

		if err = session.PlayScreenSound(r.provider, "AS2D_IF_ALTSELECT"); err != nil {
			return err
		}
		fields[2] = 0x20000
	}
	if event.Option {
		fields[14] = 1
	}
	if event.PullDownIndex != nil {

		fields = [15]C.int32_t{0: 11, 1: C.int32_t(*event.PullDownIndex), 3: C.int32_t(index), 4: C.int32_t(event.ID)}
	}
	if event.SliderStop != nil {

		fields[0], fields[1] = 20, C.int32_t(*event.SliderStop)
	}
	if event.Cell != nil {

		var err error
		event.SDKHandled, _, err = session.ExecuteWidgetContact(r.provider, a.Type, a.Data1, a.Data2, event.Option, event.Alternate)
		if err != nil {
			return err
		}
		fields[0], fields[1] = 11, C.int32_t(event.Cell.Ordinal)
		switch {
		case event.TableCell:

			shift, _, err := session.HUDQuery(r.provider, "shiftKey", 0, 0)
			if err != nil {
				return err
			}
			fields[6] = C.int32_t(shift)
			fields[1], fields[2] = C.int32_t(event.Cell.Row), 0
			fields[9], fields[10] = C.int32_t(event.Cell.Ordinal), C.int32_t(event.Cell.Row)
		case !event.TextList:
			if err = session.PlayScreenSound(r.provider, "AS2D_IF_MULTIBUTTONCLICK"); err != nil {
				return err
			}
			fields[2] = 0
		}
	}
	event.PythonResult, err = r.sendScreenInput(name, fields)
	if err != nil {
		return err
	}
	if event.Cell != nil || event.SliderStop != nil || event.PullDownIndex != nil {
		return nil
	}
	if err = session.PlayScreenSound(r.provider, screenSound(event)); err != nil {
		return err
	}
	var exits bool
	event.SDKHandled, exits, err = session.ExecuteWidgetContact(r.provider, a.Type, a.Data1, a.Data2, event.Option, event.Alternate)
	if err != nil || !exits {
		return err
	}
	if err = r.notifyScreenOff(); err != nil {
		return err
	}
	if err = r.tabs.RequestScreenClose(input.Dialog); err == nil {
		event.CloseRequested = true
	}
	return err
}

func (r *Runtime) DispatchScreenKey(code int, key session.GroundKey) (handled bool, err error) {
	if r.tabs == nil {
		return false, nil
	}
	err = r.uiCall(func() error {
		bit := func(v bool) C.int32_t {
			if v {
				return 1
			}
			return 0
		}
		var e error
		handled, e = r.tabs.VisitKeyScreens(code, key.Down, func(id int32) error {
			fields := [15]C.int32_t{0: 6, 1: C.int32_t(code), 3: bit(key.Down), 4: C.int32_t(id),
				6: bit(key.Shift), 7: bit(key.Ctrl), 8: bit(key.Alt), 11: 0x23}
			_, err := r.sendScreenInput("", fields)
			return err
		}, func(handle uint64, id int32) error {
			if err := r.notifyScreenOff(); err != nil {
				return err
			}
			return r.tabs.RequestScreenClose(handle)
		}, func() error {
			return session.HandleScreenControl(r.provider, code, key.Alt, key.Shift, key.Ctrl)
		})
		return e
	})
	return handled, err
}

func (r *Runtime) notifyScreenOff() error {
	var failure C.x5_python_failure
	return r.finishCall(C.x5_screen_closed_v1(r.handle, 0, 1, &failure), &failure)
}

func (r *Runtime) hideScreen(handle uint64) error {
	active, err := r.tabs.ScreenCall(handle, "isActive", nil)
	if err != nil || active == 0 {
		return err
	}
	if err = session.EnableWorldSounds(r.provider, true); err != nil {
		return err
	}
	voice, err := r.tabs.ScreenSound(handle)
	if err != nil {
		return err
	}
	if err = session.StopScreenSound(r.provider, voice); err != nil {
		return err
	}
	if err = r.tabs.RetireMovie(handle); err != nil {
		return err
	}
	id, err := r.tabs.ScreenCall(handle, "getPythonFileID", nil)
	if err != nil {
		return err
	}
	var f C.x5_python_failure
	if id >= 0 {
		if err = r.finishCall(C.x5_screen_closed_v1(r.handle, C.int32_t(id), 0, &f), &f); err != nil {
			return err
		}
	}
	if err = r.tabs.CloseScreen(handle); err != nil {
		return err
	}

	if id == 0 {
		if err = session.SyncTableCities(r.provider, nil); err != nil {
			return err
		}
	}
	persistent, err := r.tabs.ScreenCall(handle, "isPersistent", nil)
	if err != nil || persistent == 0 {
		return err
	}
	return session.DirtyScreenControls(r.provider)
}

func (r *Runtime) ManageHiddenScreens() error {
	if err := r.ready(); err != nil {
		return err
	}
	if r.tabs == nil {
		return nil
	}
	return r.uiCall(func() error {
		return r.tabs.ManageHiddenScreens(r.hideScreen, func() error { return session.DirtyScreenControls(r.provider) })
	})
}

func (r *Runtime) notifyMovieDone(id int32) error {
	fields := [15]C.int32_t{0: 19, 4: C.int32_t(id)}
	_, err := r.sendScreenInput("", fields)
	return err
}

func (r *Runtime) screenLink(event *gfc.ScreenEvent) error {
	target := event.Link.Target
	key := C.CString(target)
	defer C.free(unsafe.Pointer(key))
	var failure C.x5_python_failure

	if err := session.PlayLinkSelect(r.provider); err != nil {
		return err
	}
	if ok := C.x5_screen_link_v1(r.handle, key, C.size_t(len(target)), &failure); ok == 0 {
		return errors.New(C.GoString(&failure.message[0]))
	} else if failure.script != 0 {
		if err := r.reportScriptError(C.GoString(&failure.message[0])); err != nil {
			return err
		}
	}
	if err := session.Check(r.provider); err != nil {
		return err
	}
	event.Link.CallbackReported = failure.script != 0
	if event.ID < 0 {
		return nil
	}
	fields := [15]C.int32_t{0: 18, 4: C.int32_t(event.ID)}
	var err error
	event.PythonResult, err = r.sendScreenInput(target, fields)
	return err
}
