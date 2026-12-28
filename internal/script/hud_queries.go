//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
*/
import "C"
import (
	"bonasusx5/internal/session"
	"errors"
	"runtime/cgo"
	"unsafe"
)

//export x5_script_help
func x5_script_help(token C.uintptr_t, body **C.char, fields *C.int32_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if e := r.ready(); e != nil {
		*detail = C.CString(e.Error())
		return 0
	}
	text, action, option, e := session.WidgetHelp(r.provider, r.tabs)
	if e != nil {
		*detail = C.CString(e.Error())
		return 0
	}
	*body = C.CString(text)
	if action != nil {
		out := unsafe.Slice(fields, 4)
		out[0], out[1], out[2] = C.int32_t(action.Type), C.int32_t(action.Data1), C.int32_t(action.Data2)
		if option {
			out[3] = 1
		}
		return 2
	}
	return 1
}

//export x5_script_hud_query
func x5_script_hud_query(token C.uintptr_t, name *C.char, index, extra C.int32_t, a, b *C.int32_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	e := r.ready()
	if e == nil {
		var x, y int32
		key := C.GoString(name)
		if (key == "shouldDisplayFlag" || key == "shouldDisplayUnitModel") && r.tabs != nil && r.tabs.NonpassingScreen() {
			*a, *b = 0, 0
			return 1
		}
		x, y, e = session.HUDQuery(r.provider, key, int32(index), int32(extra))
		*a, *b = C.int32_t(x), C.int32_t(y)
	}
	if e != nil {
		*detail = C.CString(e.Error())
		return 0
	}
	return 1
}

func (r *Runtime) BindTextMeasure(measure func(string) (int32, error)) error {
	if e := r.ready(); e != nil {
		return e
	}
	r.measureText = measure
	return nil
}

func (r *Runtime) MeasureText(text string) (int32, error) {
	if err := r.ready(); err != nil {
		return 0, err
	}
	if r.measureText == nil {
		return 0, errors.New("text shaping requires an active display font")
	}
	return r.measureText(text)
}

//export x5_script_text_width
func x5_script_text_width(token C.uintptr_t, text *C.char, length C.size_t, width *C.int32_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	v, err := r.MeasureText(string(unsafe.Slice((*byte)(unsafe.Pointer(text)), int(length))))
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	*width = C.int32_t(v)
	return 1
}
