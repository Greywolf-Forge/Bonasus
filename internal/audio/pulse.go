//go:build pulse && linux && cgo

package audio

/*
#include <stdlib.h>
#include "pulse.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"runtime/cgo"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"
)

type serverInfo struct {
	cookie            uint32
	playback, capture string
}
type deviceQuery struct {
	result Devices
	server serverInfo
	done   bool
	err    error
}

func PulseInventory(ctx context.Context, address string) (*Devices, error) {
	if ctx == nil || address == "" || strings.ContainsRune(address, 0) {
		return nil, errors.New("missing or invalid PulseAudio server")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, server := C.CString("BonasusX5 voice device inventory"), C.CString(address)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(server))
	loop := C.pa_mainloop_new()
	if loop == nil {
		return nil, errors.New("PulseAudio mainloop allocation failed")
	}
	defer C.pa_mainloop_free(loop)
	conn := C.pa_context_new(C.pa_mainloop_get_api(loop), name)
	if conn == nil {
		return nil, errors.New("PulseAudio context allocation failed")
	}
	defer C.pa_context_unref(conn)
	failure := func() error { return fmt.Errorf("PulseAudio: %s", C.GoString(C.pa_strerror(C.pa_context_errno(conn)))) }
	if C.pa_context_connect(conn, server, C.PA_CONTEXT_NOAUTOSPAWN, nil) < 0 {
		return nil, failure()
	}
	defer C.pa_context_disconnect(conn)
	q := new(deviceQuery)
	token := cgo.NewHandle(q)
	defer token.Delete()
	wait := func(ready func() bool) error {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			state := C.pa_context_get_state(conn)
			if state == C.PA_CONTEXT_FAILED || state == C.PA_CONTEXT_TERMINATED {
				return failure()
			}
			if q.err != nil {
				return q.err
			}
			if ready() {
				return nil
			}
			var rv C.int
			pending := C.pa_mainloop_iterate(loop, 0, &rv)
			if pending < 0 {
				return failure()
			}
			if pending == 0 {
				time.Sleep(time.Millisecond)
			}
		}
	}
	if err := wait(func() bool { return C.pa_context_get_state(conn) == C.PA_CONTEXT_READY }); err != nil {
		return nil, err
	}
	identity := C.GoString(C.pa_context_get_server(conn))
	if identity == "" {
		return nil, errors.New("PulseAudio returned no server identity")
	}
	run := func(op *C.pa_operation) error {
		if op == nil {
			return failure()
		}
		defer C.pa_operation_unref(op)
		q.done = false
		if e := wait(func() bool { return C.pa_operation_get_state(op) != C.PA_OPERATION_RUNNING }); e != nil {
			if C.pa_operation_get_state(op) == C.PA_OPERATION_RUNNING {
				C.pa_operation_cancel(op)
			}
			return e
		}
		if !q.done || C.pa_operation_get_state(op) != C.PA_OPERATION_DONE {
			return errors.New("PulseAudio query ended without its final callback")
		}
		return nil
	}
	h := C.uintptr_t(token)
	if err := run(C.x5_server_info(conn, h)); err != nil {
		return nil, err
	}
	before := q.server
	if err := run(C.x5_sink_list(conn, h)); err != nil {
		return nil, err
	}
	if err := run(C.x5_source_list(conn, h)); err != nil {
		return nil, err
	}
	if err := run(C.x5_server_info(conn, h)); err != nil {
		return nil, err
	}
	if q.server != before || C.GoString(C.pa_context_get_server(conn)) != identity {
		return nil, errors.New("PulseAudio server or defaults changed during capture")
	}
	for _, rows := range [][]Device{q.result.Playback, q.result.Capture} {
		ids := make(map[string]bool, len(rows))
		indices := make(map[uint32]bool, len(rows))
		for _, r := range rows {
			if ids[r.ID] || indices[r.Index] {
				return nil, errors.New("duplicate device identity in PulseAudio direction")
			}
			ids[r.ID], indices[r.Index] = true, true
		}
	}
	q.result.Server, q.result.Cookie = identity, before.cookie
	q.result.DefaultPlayback, q.result.DefaultCapture = before.playback, before.capture
	return &q.result, nil
}

//export x5_go_pulse_server
func x5_go_pulse_server(h C.uintptr_t, present C.int, cookie C.uint32_t, playback, capture *C.char) {
	q := cgo.Handle(h).Value().(*deviceQuery)
	if present == 0 || q.done {
		q.err = errors.New("incomplete or duplicate PulseAudio server info")
		return
	}
	q.server = serverInfo{uint32(cookie), C.GoString(playback), C.GoString(capture)}
	q.done = true
}

//export x5_go_pulse_row
func x5_go_pulse_row(h C.uintptr_t, capture, eol, present C.int, index C.uint32_t, id, desc *C.char, monitor C.int) {
	q := cgo.Handle(h).Value().(*deviceQuery)
	if q.err != nil {
		return
	}
	if eol < 0 || q.done {
		q.err = errors.New("PulseAudio device list did not complete")
		return
	}
	if eol > 0 {
		q.done = true
		return
	}
	if present == 0 || index == C.PA_INVALID_INDEX || id == nil {
		q.err = errors.New("PulseAudio device has no identity")
		return
	}
	if monitor != 0 {
		q.result.MonitorCount++
		return
	}
	row := Device{uint32(index), C.GoString(id), C.GoString(desc)}
	if row.ID == "" || !utf8.ValidString(row.ID) || !utf8.ValidString(row.Description) {
		q.err = errors.New("invalid PulseAudio device text")
		return
	}
	if capture != 0 {
		q.result.Capture = append(q.result.Capture, row)
	} else {
		q.result.Playback = append(q.result.Playback, row)
	}
}
