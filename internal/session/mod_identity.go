//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdint.h>
*/
import "C"

//export x5_utility_mod_name
func x5_utility_mod_name(token C.uintptr_t, full C.int, out **C.char) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	name, e := h.catalog.ModPath(full != 0)
	if e != nil {
		h.fail(e)
		return 0
	}
	if name != "" {
		b, e := h.codePage.Encode(name)
		if e != nil {
			h.fail(e)
			return 0
		}
		*out = C.CString(b)
	}
	return 1
}
