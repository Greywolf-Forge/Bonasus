//go:build milesaudio && pulse && linux && amd64 && cgo

package audio

/*
#include <stdlib.h>
#include "pulse.h"

typedef struct {int found, done, stereo;} x5_sink_probe;
static void x5_output_info(pa_context *c,const pa_sink_info *info,int eol,void *data) {
 x5_sink_probe *result=(x5_sink_probe*)data;
 if(eol) {result->done=eol;return;}
 if(info && info->index!=PA_INVALID_INDEX && info->name) {
   result->found=1;
   const pa_channel_map *m=&info->channel_map;
   result->stereo=m->channels==2 && ((m->map[0]==PA_CHANNEL_POSITION_FRONT_LEFT && m->map[1]==PA_CHANNEL_POSITION_FRONT_RIGHT) || (m->map[1]==PA_CHANNEL_POSITION_FRONT_LEFT && m->map[0]==PA_CHANNEL_POSITION_FRONT_RIGHT));
 }
}
static pa_operation* x5_default_output(pa_context *c,x5_sink_probe *result) {
 return pa_context_get_sink_info_by_name(c,"@DEFAULT_SINK@",x5_output_info,result);
}
static void x5_set_stream_reply(pa_context *context, int success, void *data) {
 *(int*)data=success ? 1 : -1;
}
static pa_operation *x5_set_stream_gain(pa_context *context, pa_stream *stream, float gain, int *result) {
 pa_cvolume levels;
 pa_cvolume_set(&levels,pa_stream_get_sample_spec(stream)->channels,pa_sw_volume_from_linear(gain));
 return pa_context_set_sink_input_volume(context,pa_stream_get_index(stream),&levels,x5_set_stream_reply,result);
}
static pa_operation *x5_fade_gain(pa_context *context, pa_stream *stream, float gain) {
 pa_cvolume levels;
 pa_cvolume_set(&levels,pa_stream_get_sample_spec(stream)->channels,pa_sw_volume_from_linear(gain));
 return pa_context_set_sink_input_volume(context,pa_stream_get_index(stream),&levels,NULL,NULL);
}

static void x5_pause_stream_reply(pa_stream *stream, int success, void *data) {
 *(int*)data=success ? 1 : -1;
}
static pa_operation *x5_pause_stream(pa_stream *stream, int paused, int *result) {
 return pa_stream_cork(stream,paused,x5_pause_stream_reply,result);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"
)

type playbackDevice struct {
	loop *C.pa_mainloop
	ctx  *C.pa_context
}
type deviceStream struct {
	device        *playbackDevice
	raw           *C.pa_stream
	drain, resume *C.pa_operation
}

func playbackFailure(conn *C.pa_context) error {
	return fmt.Errorf("audio server: %s", C.GoString(C.pa_strerror(C.pa_context_errno(conn))))
}

func openPlayback(address string) (*playbackDevice, error) {
	loop := C.pa_mainloop_new()
	if loop == nil {
		return nil, errors.New("cannot allocate playback mainloop")
	}
	name := C.CString("BonasusX5 audio")
	defer C.free(unsafe.Pointer(name))
	conn := C.pa_context_new(C.pa_mainloop_get_api(loop), name)
	if conn == nil {
		C.pa_mainloop_free(loop)
		return nil, errors.New("cannot allocate playback context")
	}
	server := C.CString(address)
	defer C.free(unsafe.Pointer(server))
	if C.pa_context_connect(conn, server, C.PA_CONTEXT_NOAUTOSPAWN, nil) < 0 {
		err := playbackFailure(conn)
		C.pa_context_unref(conn)
		C.pa_mainloop_free(loop)
		return nil, err
	}
	return &playbackDevice{loop, conn}, nil
}

func (d *playbackDevice) close() {
	C.pa_context_disconnect(d.ctx)
	C.pa_context_unref(d.ctx)
	C.pa_mainloop_free(d.loop)
}

func (d *playbackDevice) iterate() error {
	loop, conn := d.loop, d.ctx
	deadline := time.Now().Add(serviceInterval)
	var retval C.int
	for {
		dispatched := C.pa_mainloop_iterate(loop, 0, &retval)
		if dispatched < 0 {
			return playbackFailure(conn)
		}
		if dispatched == 0 || !time.Now().Before(deadline) {
			break
		}
	}
	state := C.pa_context_get_state(conn)
	if state == C.PA_CONTEXT_FAILED || state == C.PA_CONTEXT_TERMINATED {
		return playbackFailure(conn)
	}
	return nil
}
func (d *playbackDevice) route(wait waitForDevice, stereo *bool) error {
	if err := wait(func() (bool, error) { return C.pa_context_get_state(d.ctx) == C.PA_CONTEXT_READY, nil }); err != nil {
		return err
	}
	return checkOutputRoute(d.ctx, wait, stereo)
}
func (d *playbackDevice) stream(label string, rate, channels int, gain float32, format sampleFormat, paused bool) (*deviceStream, error) {
	name := C.CString(label)
	defer C.free(unsafe.Pointer(name))
	var flags C.pa_stream_flags_t
	if paused {
		flags = C.PA_STREAM_START_CORKED
	}
	var spec C.pa_sample_format_t = C.PA_SAMPLE_S16LE
	if format == floatPCM {
		spec = C.PA_SAMPLE_FLOAT32LE
	}
	raw := C.x5_voice_stream(d.ctx, name, C.uint32_t(rate), C.uint32_t(channels), C.float(gain), spec, flags)
	if raw == nil {
		return nil, playbackFailure(d.ctx)
	}
	return &deviceStream{raw: raw, device: d}, nil
}
func (s *deviceStream) ready() (bool, error) {
	switch C.pa_stream_get_state(s.raw) {
	case C.PA_STREAM_READY:
		if uint32(C.pa_stream_get_index(s.raw)) == math.MaxUint32 {
			return false, errors.New("PulseAudio returned unusable active stream identity")
		}
		return true, nil
	case C.PA_STREAM_CREATING:
		return false, nil
	default:
		return false, playbackFailure(s.device.ctx)
	}
}
func (s *deviceStream) paused() (bool, error) {
	v := C.pa_stream_is_corked(s.raw)
	if v < 0 {
		return false, errors.New("cannot observe playback pause")
	}
	return v != 0, nil
}
func (s *deviceStream) setPaused(paused bool, wait waitForDevice) error {
	if C.pa_stream_get_state(s.raw) != C.PA_STREAM_READY {
		return errors.New("2D pause reached a stream outside ready state")
	}
	state := C.pa_stream_is_corked(s.raw)
	if state < 0 {
		return errors.New("2D pause cannot observe native cork state")
	}
	var want C.int
	if paused {
		want = 1
	}
	if state == want {
		return nil
	}
	result := (*C.int)(C.calloc(1, C.sizeof_int))
	if result == nil {
		return errors.New("cannot allocate 2D pause reply")
	}
	defer C.free(unsafe.Pointer(result))
	op := C.x5_pause_stream(s.raw, want, result)
	if op == nil {
		return errors.New("native 2D pause request was refused")
	}
	defer C.pa_operation_unref(op)
	if err := wait(func() (bool, error) {
		return C.pa_operation_get_state(op) != C.PA_OPERATION_RUNNING, nil
	}); err != nil {
		if C.pa_operation_get_state(op) == C.PA_OPERATION_RUNNING {
			C.pa_operation_cancel(op)
		}
		return err
	}
	if C.pa_operation_get_state(op) != C.PA_OPERATION_DONE || *result != 1 || C.pa_stream_is_corked(s.raw) != want {
		return errors.New("native 2D pause state was not confirmed")
	}
	return nil
}
func (s *deviceStream) gain(gain float32, wait waitForDevice) error {
	conn := s.device.ctx
	if wait == nil {
		op := C.x5_fade_gain(conn, s.raw, C.float(gain))
		if op == nil {
			return playbackFailure(conn)
		}
		C.pa_operation_unref(op)
		return nil
	}
	response := (*C.int)(C.malloc(C.sizeof_int))
	if response == nil {
		return errors.New("cannot allocate live mixer operation")
	}
	defer C.free(unsafe.Pointer(response))
	apply := func(op *C.pa_operation) error {
		if op == nil {
			return playbackFailure(conn)
		}
		defer C.pa_operation_unref(op)
		e := wait(func() (bool, error) {
			if *response < 0 {
				return false, playbackFailure(conn)
			}
			return *response > 0, nil
		})
		if e != nil && C.pa_operation_get_state(op) == C.PA_OPERATION_RUNNING {
			C.pa_operation_cancel(op)
		}
		return e
	}
	*response = 0
	return apply(C.x5_set_stream_gain(conn, s.raw, C.float(gain), response))
}
func (s *deviceStream) writable() (int, error) {
	size := C.pa_stream_writable_size(s.raw)
	if size == ^C.size_t(0) || uint64(size) > math.MaxInt {
		return 0, errors.New("invalid writable PCM size")
	}
	return int(size), nil
}

func (s *deviceStream) write(data unsafe.Pointer, length int) error {
	if C.pa_stream_write(s.raw, data, C.size_t(length), nil, 0, C.PA_SEEK_RELATIVE) < 0 {
		return errors.New("PulseAudio write failed")
	}
	return nil
}
func (s *deviceStream) startDrain() error {
	s.drain = C.pa_stream_drain(s.raw, nil, nil)
	if s.drain == nil {
		return errors.New("PulseAudio drain failed")
	}
	return nil
}
func (s *deviceStream) draining() bool { return s.drain != nil }
func (s *deviceStream) drained() (bool, error) {
	if s.drain == nil {
		return false, nil
	}
	switch C.pa_operation_get_state(s.drain) {
	case C.PA_OPERATION_CANCELLED:
		return false, errors.New("PulseAudio cancelled playback drain")
	case C.PA_OPERATION_DONE:
		return true, nil
	}
	return false, nil
}
func (s *deviceStream) resumeMovie() (bool, error) {
	if s.resume == nil {
		s.resume = C.pa_stream_cork(s.raw, 0, nil, nil)
		if s.resume == nil {
			return false, errors.New("cannot uncork movie stream")
		}
		return false, nil
	}
	switch C.pa_operation_get_state(s.resume) {
	case C.PA_OPERATION_RUNNING:
		return false, nil
	case C.PA_OPERATION_CANCELLED:
		return false, errors.New("movie uncork cancelled")
	}
	if C.pa_stream_is_corked(s.raw) != 0 {
		return false, errors.New("movie stream remained corked")
	}
	C.pa_operation_unref(s.resume)
	s.resume = nil
	return true, nil
}
func releasePulseOperation(op *C.pa_operation) {
	if op != nil {
		if C.pa_operation_get_state(op) == C.PA_OPERATION_RUNNING {
			C.pa_operation_cancel(op)
		}
		C.pa_operation_unref(op)
	}
}
func (s *deviceStream) cancelDrain() { releasePulseOperation(s.drain); s.drain = nil }
func (s *deviceStream) close() {
	s.cancelDrain()
	releasePulseOperation(s.resume)
	C.pa_stream_disconnect(s.raw)
	C.pa_stream_unref(s.raw)
}
func checkOutputRoute(conn *C.pa_context, wait func(func() (bool, error)) error, stereo *bool) error {
	probe := (*C.x5_sink_probe)(C.calloc(1, C.sizeof_x5_sink_probe))
	if probe == nil {
		return errors.New("cannot allocate default output query")
	}
	defer C.free(unsafe.Pointer(probe))
	op := C.x5_default_output(conn, probe)
	if op == nil {
		return errors.New("audio server refused default output query")
	}
	defer C.pa_operation_unref(op)
	if err := wait(func() (bool, error) { return C.pa_operation_get_state(op) != C.PA_OPERATION_RUNNING, nil }); err != nil {
		if C.pa_operation_get_state(op) == C.PA_OPERATION_RUNNING {
			C.pa_operation_cancel(op)
		}
		return err
	}
	if C.pa_operation_get_state(op) != C.PA_OPERATION_DONE || probe.found == 0 || probe.done <= 0 {
		return errors.New("audio server has no active default playback route")
	}
	*stereo = probe.stereo != 0
	return nil
}
