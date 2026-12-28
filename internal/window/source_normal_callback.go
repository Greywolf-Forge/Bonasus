//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_renderer_frame_native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
)

func (w *Window) BeforeSourceDraw(prepare, draw func(DrawProgress) error) (func() error, error) {
	if draw == nil {
		return nil, errors.New("SOURCE normal draw requires an actual prepared-packet consumer")
	}
	return w.bindDrawConsumer(prepare, draw, nil)
}

func (w *Window) BeforeSourceDrawWithEndCheck(prepare, draw, check func(DrawProgress) error) (func() error, error) {
	if draw == nil || check == nil {
		return nil, errors.New("SOURCE normal draw requires actual draw and END check consumers")
	}
	return w.bindDrawConsumer(prepare, draw, check)
}

func (w *Window) BeforeSourceDrawV2(cold, begin, draw, check func(DrawProgress) error) (func() error, error) {
	if begin == nil || draw == nil || check == nil {
		return nil, errors.New("V2 normal draw requires actual BEGIN, DRAW and END consumers")
	}
	return w.bindDrawConsumerPhases(cold, begin, draw, check)
}

func (w *Window) finishSourceNormalConsumer(r *sourceRendererFrameOwner, n sourceNormalState) error {
	consumer := w.drawConsumer
	if consumer == nil || consumer.source == nil {
		return errors.New("SOURCE normal END lost its prepared-packet consumer")
	}
	if consumer.endCheck == nil {
		return r.finishNormalEnd(n)
	}
	progress := w.drawFrame
	return r.finishNormalEndWithCheck(n, func() error {
		err := consumer.endCheck(progress)
		if w.drawConsumer != consumer || w.drawFrame != progress {
			err = errors.Join(err, errors.New("SOURCE normal END check changed its consumer or frame"))
		}
		return errors.Join(err, w.drawFailure)
	})
}

func (w *Window) setSourceNormalCallback(listener uintptr) error {
	return w.setSourceNormalCallbackVersion(listener, false)
}

func (w *Window) setSourceNormalCallbackVersion(listener uintptr, v2 bool) error {
	var failure C.x5_win_error
	var called C.int
	var ok C.int
	unwind := w.withNativeCall(func() {
		if v2 {
			ok = C.x5_source_normal_callback_v2_set(w.native, C.uintptr_t(listener), &called, &failure)
		} else {
			ok = C.x5_source_normal_callback_v1_set(w.native, C.uintptr_t(listener), &called, &failure)
		}
	})
	if called != 0 {
		w.normalCallbackAttempted = true
		if listener != 0 {
			w.normalCallbackV2 = v2
		}
	}
	err := privateSceneNativeResult(ok, &failure, unwind)
	if err == nil {
		w.normalCallbackAttempted = listener != 0
		w.normalCallbackV2 = listener != 0 && v2
	} else if listener == 0 && called != 0 {

		state, observedErr := w.observeSourceRenderWindow()
		err = errors.Join(err, observedErr)
		if state.known && !state.physicalScopeActive && state.selectedGroup == 0 &&
			state.normal.known && !state.normal.registered && !state.normal.active &&
			!state.normal.cleanupPending && (!v2 || state.normal.v2Retirement(state, true) == nil) {
			w.normalCallbackAttempted = false
			w.normalCallbackV2 = false
		}
	}
	return err
}

func (w *Window) cleanupSourceNormalFrame() error {
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_source_normal_cleanup_v1(w.native, &failure) })
	return privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) unbindSourceNormalCallback() error {
	if !w.normalCallbackAttempted {
		return nil
	}
	r := w.sourceRendererFrameBinding
	if r == nil || w.sourceRendererFrame != r || r.window != w {
		return errors.New("SOURCE normal detach lost its original renderer owner")
	}
	var retirement error
	if w.drawFailure != nil {

		if w.drawRunning || w.nativeIterating || w.nativeCallDepth != 0 || w.nativeDraining {
			return errors.New("SOURCE normal detach cannot retire inside a callback or native call")
		}
		if !r.retired || r.busy() || r.currentHold != nil {
			retirement = w.closeSourceRendererFrame()
		}

		if w.sourceRendererFrameBinding != r || w.sourceRendererFrame != r || r.window != w ||
			!r.retired || r.busy() || r.currentHold != nil {
			return errors.Join(retirement, errors.New("SOURCE normal detach retains its rejected-frame owner"))
		}
	} else if (r.frame != nil && r.frame.normalEnclosing) || r.early != nil || r.earlyPending != nil {
		return errors.New("SOURCE normal detach cannot discard an unfinished normal frame")
	}
	return errors.Join(retirement, w.setSourceNormalCallbackVersion(0, w.normalCallbackV2))
}

//export x5_go_window_source_normal
func x5_go_window_source_normal(token C.uintptr_t, phase C.int64_t) (code C.int64_t) {
	code = 1
	var w *Window
	defer func() {
		if v := recover(); v != nil {
			if w != nil && w.drawFailure == nil {
				w.drawFailure = fmt.Errorf("SOURCE normal callback panicked: %v", v)
			}
		}
	}()

	w = cgo.Handle(token).Value().(*Window)
	if w == nil {
		return
	}
	if w.drawFailure != nil {
		return
	}
	if err := w.check(); err != nil {
		w.drawFailure = err
		return
	}
	if w.drawRunning {
		w.drawFailure = errors.New("recursive SOURCE normal callback")
		return
	}
	w.drawRunning = true
	if w.measureAssets {
		switch phase {
		case 0:
			defer w.iterationTiming.SourceBegin.start().finish()
		case 1:
			defer w.iterationTiming.SourceDraw.start().finish()
		case 2:
			defer w.iterationTiming.SourceEnd.start().finish()
		}
	}
	defer w.finishDrawCallback()
	r, err := w.currentSourceRendererFrame()
	if err == nil {
		switch int64(phase) {
		case 0:
			consumer, progress := w.drawConsumer, w.drawFrame
			if !w.normalCallbackV2 || consumer == nil || consumer.earlyBegin == nil {
				err = errors.New("V2 BEGIN lost its actual publication consumer")
				break
			}
			var state sourceRenderWindowState
			state, err = r.native.observeSourceRenderWindow()
			if err == nil {
				err = r.earlyCallbackContext(progress, state, 0)
			}
			if err == nil {
				err = consumer.earlyBegin(progress)
			}
			if err == nil && (w.drawConsumer != consumer || w.drawFrame != progress || r.early == nil) {
				err = errors.New("V2 BEGIN did not retain its same consumer and acquired frame")
			}
			if err == nil {
				state, err = r.native.observeSourceRenderWindow()
				if err == nil {
					err = r.validateEarlyAt(r.early.land, r.early, state, 0)
				}
			}
			err = r.rememberEarlyError(errors.Join(err, w.drawFailure))
		case 1:
			if w.drawConsumer == nil || w.drawConsumer.source == nil {
				err = errors.New("SOURCE normal callback lost its prepared-packet consumer")
				break
			}
			var reached sourceNativeOutcome
			before := r.frame
			if w.normalCallbackV2 {
				reached, err = r.beginEarlyNormal()
			} else {
				reached, err = r.begin(false)
			}
			if r.frame != nil && r.frame != before {
				r.frame.normalEnclosing = true
			}
			if err == nil && (!reached.known || !reached.completed) {
				err = errors.New("SOURCE normal begin did not complete")
			}
			if err == nil {
				err = w.drawConsumer.source(w.drawFrame)
			}
			if err == nil && w.normalCallbackV2 {
				if r.early == nil || r.early.consumer != w.drawConsumer || r.early.progress != w.drawFrame {
					err = errors.New("V2 DRAW changed its acquired consumer or DrawProgress")
				} else {
					err = r.earlyFailure
				}
			}
			if err == nil {
				var closed bool
				closed, err = r.releaseNormalPhysical()
				if err == nil && !closed {
					err = errors.New("SOURCE normal physical permit remains owned")
				}
			}
		case 2:
			var state sourceRenderWindowState
			state, err = r.native.observeSourceRenderWindow()
			if err == nil {
				err = w.finishSourceNormalConsumer(r, state.normal)
			}
		default:
			err = errors.New("unknown SOURCE normal callback phase")
		}
	}
	if err != nil {
		if r != nil && w.normalCallbackV2 {
			r.rememberEarlyError(err)
		}
		if w.drawFailure == nil {
			w.drawFailure = err
		}
		return
	}
	return 0
}
