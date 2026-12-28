//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
*/
import "C"

import (
	"encoding/json"
	"runtime/cgo"

	"bonasusx5/internal/session"
)

//export x5_script_globe_layers
func x5_script_globe_layers(token C.uintptr_t, output, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if e := r.ready(); e != nil {
		*detail = C.CString(e.Error())
		return 0
	}
	layers, e := session.ReadGlobeLayers(r.provider)
	if e == nil {
		var data []byte
		data, e = json.Marshal(layers)
		if e == nil {
			*output = C.CString(string(data))
			return 1
		}
	}
	*detail = C.CString(e.Error())
	return 0
}

//export x5_script_globe_option_name
func x5_script_globe_option_name(token C.uintptr_t, layer, option C.int32_t, output **C.char, length *C.size_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if err := r.ready(); err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	name, err := session.GlobeOptionName(r.provider, int(layer), int(option))
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	*output = C.CString(name)
	*length = C.size_t(len(name))
	return 1
}
