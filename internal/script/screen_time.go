//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
int x5_python_screen_time_v1(struct x5_python*,int32_t,float,x5_python_failure*);
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
	"errors"
)

func (r *Runtime) UpdatePresentedScreens(t gfc.ScreenTick) error {
	if e := r.ready(); e != nil {
		return e
	}
	if r.tabs == nil {
		return errors.New("screen time outside its UI lifetime")
	}

	output, err := session.SoundOutput(r.provider)
	if err != nil {
		return err
	}
	output.AdvanceScripts()
	return r.uiCall(func() error {
		return r.tabs.VisitTimedScreens(t, func(id int32, seconds float32) error {
			if e := r.Import("CvScreensInterface"); e != nil {
				return e
			}
			var fail C.x5_python_failure
			return r.finishCall(C.x5_python_screen_time_v1(r.handle, C.int32_t(id), C.float(seconds), &fail), &fail)
		})
	})
}
