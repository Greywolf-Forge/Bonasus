//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "text.h"
*/
import "C"
import (
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"strings"
	"unsafe"
)

//export x5_text_reject
func x5_text_reject(token C.uintptr_t, reason *C.char) {
	h := cgo.Handle(token).Value().(*services)
	h.fail(errors.New(C.GoString(reason)))
}

//export x5_text_format
func x5_text_format(token C.uintptr_t, key *C.x5_wide, size C.size_t, args *C.x5_text_arg, argc C.size_t, flags C.uint32_t, limit C.uint64_t, output **C.x5_wide, length *C.size_t) C.int {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed || h.translations == nil {
		h.fail(errors.New("SDK text requested outside a loaded catalog"))
		return 0
	}
	name, err := wideText(key, size)
	if err != nil {
		h.fail(err)
		return 0
	}
	values := make([]gametext.Argument, int(argc))
	for i, a := range unsafe.Slice(args, int(argc)) {
		if a.kind == 1 {
			values[i].Number = int32(a.value)
			continue
		}
		values[i].IsText = true
		switch {
		case a.flags != 0:
			values[i].Text = "???"
		case a.length == 0:
		case a.kind == 2:
			values[i].Text, err = wideText((*C.x5_wide)(a.data), C.size_t(a.length))
		case a.kind == 3:
			data := unsafe.Slice((*byte)(a.data), int(a.length))
			var t strings.Builder
			for _, b := range data {
				t.WriteRune(rune(b))
			}
			values[i].Text = t.String()
		}
		if err != nil || strings.IndexByte(values[i].Text, 0) >= 0 {
			h.fail(fmt.Errorf("invalid text argument %d for %q", i+1, name))
			return 0
		}
	}
	v, err := h.translations.Format(name, values)
	if err != nil {
		h.fail(err)
		return 0
	}
	if flags != 0 && strings.Contains(v, "%") {
		h.fail(fmt.Errorf("text %q unsuitable for original SDK printf sink", name))
		return 0
	}
	runes := sdkUnits([]rune(v))
	if uint64(len(runes)) > uint64(limit) {
		h.fail(fmt.Errorf("translated %q exceeds SDK destination", name))
		return 0
	}
	*length = C.size_t(len(runes))
	if len(runes) > 0 {
		b := unsafe.Slice((*byte)(unsafe.Pointer(&runes[0])), len(runes)*sdkUnitBytes)
		*output = (*C.x5_wide)(C.CBytes(b))
	}
	return 1
}

//export x5_object_text
func x5_object_text(token C.uintptr_t, key *C.x5_wide, n C.size_t, form C.uint32_t, raw C.int, output **C.x5_wide, length *C.size_t) C.int {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed || h.translations == nil {
		h.fail(errors.New("object text requires an active SDK catalog"))
		return 0
	}
	k, e := wideText(key, n)
	if e != nil {
		h.fail(e)
		return 0
	}
	text, e := h.translations.Object(k, uint32(form), raw != 0)
	if e != nil {
		h.fail(e)
		return 0
	}
	v := sdkUnits([]rune(text))
	*length = C.size_t(len(v))
	if len(v) > 0 {
		*output = (*C.x5_wide)(C.CBytes(unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*sdkUnitBytes)))
	}
	return 1
}

//export x5_num_forms
func x5_num_forms(token C.uintptr_t, key *C.x5_wide, n C.size_t, out *C.uint32_t) C.int {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed || h.translations == nil {
		h.fail(errors.New("form count requires an active SDK catalog"))
		return 0
	}
	k, e := wideText(key, n)
	if e != nil {
		h.fail(e)
		return 0
	}
	count, e := h.translations.Forms(k)
	if e != nil {
		h.fail(e)
		return 0
	}
	if count > math.MaxUint32 {
		h.fail(errors.New("form count exceeds SDK uint32"))
		return 0
	}
	*out = C.uint32_t(count)
	return 1
}
