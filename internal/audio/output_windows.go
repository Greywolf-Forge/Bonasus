//go:build milesaudio && bink && amd64 && cgo

// SPDX-License-Identifier: MIT
package audio

/*
#cgo LDFLAGS: -lxaudio2_9 -lole32 -luuid
#include "xaudio.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"unsafe"
)

type playbackDevice struct {
	raw    *C.x5_xaudio
	stereo bool
}
type deviceStream struct {
	raw   *C.x5_voice
	label string
	drain bool
}

func audioError(op string, hr C.int32_t) error {
	if hr < 0 {
		return fmt.Errorf("XAudio2 %s: HRESULT %#08x", op, uint32(hr))
	}
	return nil
}
func (s *deviceStream) result(op string, hr C.int32_t) error {
	if hr < 0 {
		return audioError(op+" "+s.label, hr)
	}
	return nil
}

func nativeFlag(on bool) C.int32_t {
	if on {
		return 1
	}
	return 0
}

func openPlayback(address string) (*playbackDevice, error) {
	if address != "default" {
		return nil, fmt.Errorf("invalid Windows audio endpoint %q", address)
	}

	runtime.LockOSThread()
	var raw *C.x5_xaudio
	var stereo C.int32_t
	if err := audioError("open", C.x5_xaudio_open(&raw, &stereo)); err != nil {
		runtime.UnlockOSThread()
		return nil, err
	}
	return &playbackDevice{raw, stereo != 0}, nil
}
func (d *playbackDevice) close() {
	C.x5_xaudio_close(d.raw)
	runtime.UnlockOSThread()
}
func (d *playbackDevice) iterate() error { return audioError("engine", C.x5_xaudio_check(d.raw)) }
func (d *playbackDevice) route(_ waitForDevice, stereo *bool) error {
	if err := d.iterate(); err != nil {
		return err
	}
	*stereo = d.stereo
	return nil
}
func (d *playbackDevice) stream(label string, rate, channels int, gain float32, format sampleFormat, paused bool) (*deviceStream, error) {
	if rate <= 0 || rate > math.MaxUint32 || (channels != 1 && channels != 2) || (format != signedPCM && format != floatPCM) {
		return nil, errors.New("invalid XAudio2 PCM format")
	}
	var raw *C.x5_voice
	if err := audioError("create "+label, C.x5_voice_open(d.raw, C.uint32_t(rate), C.uint32_t(channels), nativeFlag(format == floatPCM), C.float(gain), nativeFlag(paused), &raw)); err != nil {
		return nil, err
	}
	return &deviceStream{raw: raw, label: label}, nil
}
func (s *deviceStream) observe(submit bool) (C.x5_progress, error) {
	var state C.x5_progress
	err := audioError(s.label, C.x5_voice_check(s.raw, nativeFlag(submit), &state))
	if err != nil {
		err = fmt.Errorf("%w (progress, played %d of %d frames, queued %d of %d buffers)", err, state.played, state.submitted, state.queued, state.active)
	}
	return state, err
}
func (s *deviceStream) ready() (bool, error) {
	_, err := s.observe(false)
	return err == nil, err
}
func (s *deviceStream) paused() (bool, error) {
	state, err := s.observe(false)
	return state.paused != 0, err
}
func (s *deviceStream) setPaused(paused bool, _ waitForDevice) error {
	return s.result("pause", C.x5_voice_pause(s.raw, nativeFlag(paused)))
}
func (s *deviceStream) gain(gain float32, _ waitForDevice) error {
	return s.result("gain", C.x5_voice_gain(s.raw, C.float(gain)))
}
func (s *deviceStream) writable() (int, error) {
	state, err := s.observe(true)
	return int(state.writable), err
}
func (s *deviceStream) write(data unsafe.Pointer, length int) error {
	if length <= 0 || length > math.MaxUint32 || s.drain {
		return errors.New("invalid XAudio2 write")
	}
	return s.result("write", C.x5_voice_write(s.raw, data, C.uint32_t(length)))
}
func (s *deviceStream) startDrain() error {
	if _, err := s.observe(true); err != nil {
		return err
	}
	s.drain = true
	return nil
}
func (s *deviceStream) draining() bool { return s.drain }
func (s *deviceStream) drained() (bool, error) {
	if !s.drain {
		return false, nil
	}
	state, err := s.observe(false)
	return err == nil && state.queued == 0, err
}
func (s *deviceStream) resumeMovie() (bool, error) {
	if err := s.setPaused(false, nil); err != nil {
		return false, err
	}
	return s.ready()
}
func (s *deviceStream) cancelDrain() { s.drain = false }
func (s *deviceStream) close()       { C.x5_voice_close(s.raw) }
