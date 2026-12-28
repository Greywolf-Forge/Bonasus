//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

type cityPlot struct{ x, y int32 }

type cityTransfer struct {
	owner int32
	refs  unsafe.Pointer
}

type cityTransfers map[cityPlot]cityTransfer

func (t cityTransfers) discard(plot cityPlot) {
	if old, ok := t[plot]; ok {
		delete(t, plot)
		C.x5_map_release_args_v1(old.refs)
	}
}

func (t cityTransfers) reset() {
	for plot := range t {
		t.discard(plot)
	}
}

func (r *Runtime) cityEvent(args unsafe.Pointer, invoke func() error) error {
	var event C.x5_city_event
	var failure C.x5_python_failure
	if C.x5_python_city_event_v1(r.provider.Handle, r.provider.Base, args, &event, &failure) == 0 {
		return fmt.Errorf("SDK city event: %s", C.GoString(&failure.message[0]))
	}
	plot := cityPlot{int32(event.x), int32(event.y)}
	switch event.event {
	case C.X5_CITY_LOST:

		err := invoke()
		r.cityTransfers.discard(plot)
		var refs unsafe.Pointer
		if C.x5_python_city_detach_v1(event.city, &refs, &failure) == 0 {
			return errors.Join(err, fmt.Errorf("detach city handles: %s", C.GoString(&failure.message[0])))
		}
		if refs != nil {
			if r.cityTransfers == nil {
				r.cityTransfers = make(cityTransfers)
			}
			r.cityTransfers[plot] = cityTransfer{int32(event.owner), refs}
		}
		return err
	case C.X5_CITY_ACQUIRED:

		old, found := r.cityTransfers[plot]
		if found && old.owner == int32(event.previous) && event.previous != event.owner {
			if C.x5_python_city_attach_v1(event.city, old.refs, &failure) == 0 {
				r.cityTransfers.discard(plot)
				return fmt.Errorf("attach city handles: %s", C.GoString(&failure.message[0]))
			}
		}
		r.cityTransfers.discard(plot)
	case C.X5_CITY_FOUNDED:
		r.cityTransfers.discard(plot)
	case C.X5_CITY_RESET:
		r.cityTransfers.reset()
	}
	return invoke()
}
