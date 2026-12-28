//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "game_info.h"
#include "world_builder.h"
*/
import "C"

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

//export x5_game_digest_v1
func x5_game_digest_v1(input *C.char) *C.char {
	if input == nil {
		return nil
	}
	result := md5.Sum([]byte(C.GoString(input)))
	return C.CString(hex.EncodeToString(result[:]))
}

func (h *services) effectiveGameLevel(mod, base unsafe.Pointer) (int32, error) {
	var v C.int
	var f C.x5_failure
	if C.x5_builder_sdk_v1(mod, base, C.X5_WB_CAN_OPEN, &v, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	if v == 0 {
		return 0, nil
	}
	return h.cheatLevel, nil
}

//export x5_effective_level_v1
func x5_effective_level_v1(token C.uintptr_t, mod, base unsafe.Pointer) C.int32_t {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	value, err := h.effectiveGameLevel(mod, base)
	if err != nil {
		h.fail(err)
	}
	return C.int32_t(value)
}

//export x5_set_level_v1
func x5_set_level_v1(token C.uintptr_t, mod, base unsafe.Pointer, value C.int32_t) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	h.cheatLevel = int32(value)
	var exists, unused C.int
	var f C.x5_failure
	if C.x5_game_pointer_v1(mod, base, &exists, &f) == 0 || exists != 0 && C.x5_builder_sdk_v1(mod, base, C.X5_WB_DEBUG_CACHE, &unused, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
	}
}

type gameInfoMessage struct {
	name, encoded []C.x5_wide
}

//export x5_send_game_info_v1
func x5_send_game_info_v1(token C.uintptr_t, name *C.x5_wide, n C.size_t, encoded *C.x5_wide, m C.size_t) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	if h.shuttingDown {
		h.fail(errors.New("game information during SDK shutdown"))
		return
	}
	msg := gameInfoMessage{
		name:    append([]C.x5_wide(nil), unsafe.Slice(name, n)...),
		encoded: append([]C.x5_wide(nil), unsafe.Slice(encoded, m)...),
	}
	h.transport.enqueue(localMessage{app: msg})
}

func (m gameInfoMessage) execute(p gamecore.Provider) error {
	var f C.x5_failure
	if C.x5_apply_game_info_v1(p.Handle, p.Base,
		(*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(m.name))), C.size_t(len(m.name)),
		(*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(m.encoded))), C.size_t(len(m.encoded)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
