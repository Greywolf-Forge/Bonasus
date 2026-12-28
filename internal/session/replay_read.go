//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "replay.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
	"errors"
	"runtime/cgo"
	"unsafe"
)

func ReadReplay(p gamecore.Provider, raw []byte) (ReplaySummary, error) {
	if e := Check(p); e != nil {
		return ReplaySummary{}, e
	}
	var f C.x5_failure
	var n C.int
	if C.x5_replay_size(p.Handle, p.Base, &n, &f) == 0 {
		return ReplaySummary{}, errors.New(C.GoString(&f.text[0]))
	}
	return readReplay(p, raw, int(n), nil)
}
func readReplay(p gamecore.Provider, raw []byte, size int, scan unsafe.Pointer) (ReplaySummary, error) {
	var f C.x5_failure
	blocks, e := save.ReplayBlocks(raw, size)
	if e != nil {
		if scan != nil {
			return ReplaySummary{}, nil
		}
		return ReplaySummary{}, e
	}
	in := &initInput{reader: save.NewReader(raw)}
	handle := cgo.NewHandle(in)
	defer handle.Delete()
	var o C.x5_replay_summary
	ok := C.x5_read_replay(p.Handle, p.Base, C.uintptr_t(handle), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(blocks))), C.size_t(len(blocks)), &o, scan, &f)
	if in.err != nil {
		return ReplaySummary{}, in.err
	}
	if e := Check(p); e != nil {
		return ReplaySummary{}, e
	}
	if ok == 0 {
		return ReplaySummary{}, errors.New(C.GoString(&f.text[0]))
	}
	if scan != nil && o.read == 0 {
		return ReplaySummary{}, nil
	}
	if in.reader.Left() != 0 {
		return ReplaySummary{}, errors.New("original replay reader left unconsumed input")
	}
	return replaySummary(o), nil
}
