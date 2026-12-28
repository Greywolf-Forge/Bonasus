//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "init_save.h"
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type saveOutput struct {
	w   io.Writer
	err error
}

func (s *saveOutput) write(b []byte) C.int {
	if s.err != nil {
		return 0
	}
	if len(b) == 0 {
		return 1
	}
	n, err := s.w.Write(b)
	if err != nil {
		s.err = err
		return 0
	}
	if n != len(b) {
		s.err = io.ErrShortWrite
		return 0
	}
	return 1
}

//export x5_write_save_bytes
func x5_write_save_bytes(token C.uintptr_t, data unsafe.Pointer, size C.size_t, booleans C.int) C.int {
	s := cgo.Handle(token).Value().(*saveOutput)
	if uint64(size) > math.MaxInt || (data == nil && size != 0) {
		s.err = errors.New("invalid SDK output span")
		return 0
	}
	b := unsafe.Slice((*byte)(data), int(size))
	if booleans != 0 {
		for _, v := range b {
			if v > 1 {
				s.err = errors.New("SDK returned a noncanonical save boolean")
				return 0
			}
		}
	}
	return s.write(b)
}

//export x5_write_save_text
func x5_write_save_text(token C.uintptr_t, data unsafe.Pointer, count C.size_t, wide C.int, units *C.uint32_t) C.int {
	s := cgo.Handle(token).Value().(*saveOutput)
	if uint64(count) > math.MaxUint32 || (data == nil && count != 0) {
		s.err = errors.New("invalid SDK text span")
		return 0
	}
	if wide != 0 {
		text, err := sdkRunes(data, int(count))
		if err != nil {
			s.err = err
			return 0
		}
		wire, err := save.AppendWide(nil, text)
		if err != nil {
			s.err = err
			return 0
		}
		*units = C.uint32_t(binary.LittleEndian.Uint32(wire[:4]))
		return s.write(wire)
	}
	*units = C.uint32_t(count)
	var prefix [4]byte
	binary.LittleEndian.PutUint32(prefix[:], uint32(count))
	if s.write(prefix[:]) == 0 {
		return 0
	}
	return s.write(unsafe.Slice((*byte)(data), int(count)))
}

func WriteInitCore(p gamecore.Provider, w io.Writer) error {
	if w == nil || p.Handle == nil || p.Base == nil {
		return errors.New("active SDK provider and save output required")
	}
	sink := &saveOutput{w: w}
	h := cgo.NewHandle(sink)
	defer h.Delete()
	var diag C.x5_failure
	ok := C.x5_write_active_init_v1(p.Handle, p.Base, C.uintptr_t(h), &diag)
	if sink.err != nil {
		return sink.err
	}
	if ok == 0 {
		return errors.New(C.GoString(&diag.text[0]))
	}
	return nil
}
