//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "bridge.h"
int x5_receive_diplo_event_v1(void*,void*,int32_t,int32_t,int32_t,int32_t,int32_t,x5_failure*);
*/
import "C"

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
)

type diplomacyEvent struct {
	active, counterpart, event, data1, data2 int32
}

func QueueDiplomacyEvent(p gamecore.Provider, counterpart, event, data1, data2 int) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	active, count, err := dealSeat(p)
	if err != nil || active == -1 {
		return err
	}
	if active < 0 || active >= count || counterpart < 0 || counterpart >= int(count) || counterpart == int(active) {
		return errors.New("invalid diplomacy event participants")
	}
	for _, v := range []int{event, data1, data2} {
		if v < math.MinInt32 || v > math.MaxInt32 {
			return errors.New("diplomacy event exceeds the SDK integer range")
		}
	}
	m := diplomacyEvent{int32(active), int32(counterpart), int32(event), int32(data1), int32(data2)}
	h.transport.enqueue(localMessage{app: m})
	return nil
}

func (m diplomacyEvent) execute(p gamecore.Provider) error {
	var f C.x5_failure
	if C.x5_receive_diplo_event_v1(p.Handle, p.Base, C.int32_t(m.active), C.int32_t(m.counterpart), C.int32_t(m.event), C.int32_t(m.data1), C.int32_t(m.data2), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
