//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "bridge.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
)

type FrameUpdate struct {
	Called, VisualChange bool
}

func ReportFrameUpdate(p gamecore.Provider, seconds float32) (FrameUpdate, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return FrameUpdate{}, e
	}
	if !(seconds >= 0 && seconds <= .25) {
		return FrameUpdate{}, errors.New("outer frame interval outside SDK range")
	}
	calls := h.python.eventCalls
	revision, motion, camera := h.entities.visualRevision, h.entities.motions, h.camera
	var failure C.x5_failure
	if C.x5_app_frame_update(p.Handle, p.Base, C.float(seconds), &failure) == 0 {
		return FrameUpdate{}, errors.New(C.GoString(&failure.text[0]))
	}
	return FrameUpdate{Called: h.python.eventCalls != calls, VisualChange: revision != h.entities.visualRevision || motion != h.entities.motions || camera != h.camera}, Check(p)
}

func ReportApplicationInit(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.python == nil || h.art == nil || len(h.sources) != 0 || h.appInitialized {
		return errors.New("SDK Init event requires its interpreter and art manager before XML")
	}
	h.appInitialized = true
	return h.reportLifecycleEvent(p, 0)
}

func ReportApplicationActive(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.python == nil || !h.appInitialized {
		return errors.New("application activation requires the initialized event manager")
	}
	return h.reportLifecycleEvent(p, 3)
}

func ReportApplicationExit(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.python == nil || !h.appInitialized {
		return errors.New("exit outside initialized application")
	}
	h.appInitialized = false
	return h.reportLifecycleEvent(p, 1)
}

func (h *services) reportLifecycleEvent(p gamecore.Provider, closing C.int) error {
	calls := h.python.eventCalls
	var f C.x5_failure
	if C.x5_app_event_v1(p.Handle, p.Base, closing, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	if h.python.eventCalls == calls {
		return errors.New("SDK application event did not enter its Python handler")
	}
	return nil
}
