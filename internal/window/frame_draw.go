//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "window.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
)

type DrawProgress struct{ Begun, Completed uint64 }

func (w *Window) DrawProgress() (DrawProgress, error) {
	if err := w.check(); err != nil {
		return DrawProgress{}, err
	}
	var begun, completed C.uint64_t
	var failure C.x5_win_error
	if C.x5_window_draw_progress_v1(w.native, &begun, &completed, &failure) == 0 {
		return DrawProgress{}, errors.New(C.GoString(&failure.text[0]))
	}
	return DrawProgress{uint64(begun), uint64(completed)}, nil
}

type drawConsumer struct {
	consume    func(DrawProgress) error
	earlyBegin func(DrawProgress) error
	source     func(DrawProgress) error
	endCheck   func(DrawProgress) error
}

func (w *Window) BeforeDraw(consume func(DrawProgress) error) (func() error, error) {
	return w.bindDrawConsumer(consume, nil, nil)
}

func (w *Window) bindDrawConsumer(consume, source, endCheck func(DrawProgress) error) (func() error, error) {
	return w.bindDrawConsumerPhases(consume, nil, source, endCheck)
}

func (w *Window) bindDrawConsumerPhases(consume, earlyBegin, source, endCheck func(DrawProgress) error) (func() error, error) {
	if err := w.check(); err != nil {
		return nil, err
	}
	if consume == nil || (endCheck != nil && source == nil) ||
		(earlyBegin != nil && (source == nil || endCheck == nil)) || w.drawConsumer != nil || w.drawRunning {
		return nil, errors.New("frame_pre_draw requires one actual presentation consumer")
	}
	if w.drawFailure != nil {
		return nil, w.drawFailure
	}
	if err := w.listenBeforeDraw(); err != nil {
		return nil, err
	}
	if source != nil {
		r, err := w.currentSourceRendererFrame()
		if err != nil {
			return nil, err
		}
		if earlyBegin != nil {
			if err := r.prepareEarlyRegistration(); err != nil {
				return nil, err
			}
		}
	}
	consumer := &drawConsumer{consume: consume, earlyBegin: earlyBegin, source: source, endCheck: endCheck}
	w.drawConsumer = consumer
	if source != nil {
		if err := w.setSourceNormalCallbackVersion(uintptr(w.drawListener), earlyBegin != nil); err != nil {
			w.drawConsumer = nil
			if w.normalCallbackAttempted && w.drawFailure == nil {
				w.drawFailure = err
			}
			return nil, err
		}
	}
	return func() error {
		if err := w.check(); err != nil {
			return err
		}
		if w.drawRunning {
			return errors.New("frame_pre_draw consumer cannot retire during its callback")
		}
		if w.drawConsumer == consumer {
			if consumer.source != nil {
				err := w.unbindSourceNormalCallback()
				if w.drawConsumer != consumer {
					return errors.Join(err, errors.New("SOURCE normal detach changed its presentation consumer"))
				}
				if !w.normalCallbackAttempted {

					w.drawConsumer = nil
				}
				return err
			}
			w.drawConsumer = nil
		}
		return nil
	}, nil
}

func (w *Window) listenBeforeDraw() error {
	if w.drawListener != 0 {
		return nil
	}
	token := cgo.NewHandle(w)
	var failure C.x5_win_error
	if C.x5_window_before_draw_v1(w.native, C.uintptr_t(token), &failure) == 0 {
		token.Delete()
		return errors.New(C.GoString(&failure.text[0]))
	}
	w.drawListener = token
	return nil
}

func (w *Window) retireBeforeDraw() error {
	if err := w.unbindSourceNormalCallback(); err != nil {
		return err
	}
	w.drawConsumer = nil
	if w.drawListener == 0 {
		return nil
	}
	var failure C.x5_win_error
	if C.x5_window_before_draw_v1(w.native, 0, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

//export x5_go_window_before_draw
func x5_go_window_before_draw(token C.uintptr_t, begun, completed C.uint64_t) {
	w := cgo.Handle(token).Value().(*Window)
	if w.drawFailure != nil {
		return
	}
	if err := w.check(); err != nil {
		w.drawFailure = err
		return
	}
	if w.drawRunning {
		w.drawFailure = errors.New("recursive frame_pre_draw signal")
		return
	}
	w.drawRunning = true
	if w.measureAssets {
		defer w.iterationTiming.PreDraw.start().finish()
	}
	w.drawFrame = DrawProgress{uint64(begun), uint64(completed)}
	defer w.finishDrawCallback()
	err := w.revealTextLists(true, nil)
	if err == nil && w.drawConsumer != nil {
		if !w.residentRaster {
			err = w.drawConsumer.consume(w.drawFrame)
		} else if work := w.residentWork; work != nil {

			w.residentWork = nil
			err = work()
		}
	}
	if w.drawFailure == nil {
		w.drawFailure = err
	}
}
