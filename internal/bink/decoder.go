//go:build bink && (linux || windows) && amd64 && cgo

package bink

/*
#cgo CXXFLAGS: -std=c++20
#cgo windows LDFLAGS: -lavformat -lavcodec -lavutil -lswresample -lswscale
#cgo linux pkg-config: libavformat libavcodec libavutil libswresample libswscale
#include "codec.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"runtime/cgo"
	"slices"
	"sync"
	"time"
	"unsafe"

	"bonasusx5/internal/assets"
)

type source struct {
	reader io.ReaderAt
	err    error
}

//export x5GoBinkReadAt
func x5GoBinkReadAt(handle C.uintptr_t, dst *C.uint8_t, capacity C.int, offset C.int64_t) C.int {
	input := cgo.Handle(handle).Value().(*source)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(dst)), int(capacity))
	n, err := input.reader.ReadAt(buf, int64(offset))
	if err != nil && !errors.Is(err, io.EOF) {
		input.err = err
	}
	return C.int(n)
}

type Decoder struct {
	mu       sync.Mutex
	ptr      *C.x5_bink
	input    *source
	file     io.Closer
	handle   cgo.Handle
	info     Info
	life     context.Context
	cancel   context.CancelFunc
	join     func()
	terminal error
}

func interrupt(ctx context.Context, ptr *C.x5_bink) func() {
	if ctx.Done() == nil {
		return func() {}
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { C.x5_bink_cancel(ptr); close(done) })
	return func() {
		if !stop() {
			<-done
		}
	}
}

func Open(ctx context.Context, catalog *assets.Catalog, path string, selectTracks Selection) (*Decoder, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if catalog == nil {
		return nil, errors.New("Bink: missing catalog")
	}
	if selectTracks.Streams > Audio || selectTracks.AudioTrack < 0 || selectTracks.AudioTrack > math.MaxInt32 {
		return nil, errors.New("Bink: invalid track selection")
	}
	file, provenance, err := catalog.Open(path)
	if err != nil {
		return nil, err
	}
	reader, ok := file.(io.ReaderAt)
	if !ok {
		file.Close()
		return nil, errors.New("Bink: catalog stream lacks random access")
	}
	d := &Decoder{file: file, input: &source{reader: reader}}
	d.handle = cgo.NewHandle(d.input)
	d.ptr = C.x5_bink_create(C.uintptr_t(d.handle), C.int64_t(provenance.Size))
	if d.ptr == nil {
		d.handle.Delete()
		file.Close()
		return nil, errors.New("Bink: cannot allocate decoder")
	}
	d.life, d.cancel = context.WithCancel(ctx)
	d.join = interrupt(d.life, d.ptr)
	var header C.x5_bink_info
	rc := C.x5_bink_open(d.ptr, C.int(selectTracks.Streams), C.int(selectTracks.AudioTrack), &header)
	if err = d.result(ctx, rc); err != nil {
		d.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	d.info = Info{Source: provenance, Width: int(header.width), Height: int(header.height), Frames: int64(header.frames),
		FrameRateNum: int(header.fps_num), FrameRateDen: int(header.fps_den), Duration: time.Duration(header.duration_ns),
		AudioTracks: make([]AudioTrack, int(header.track_count))}
	for i := range d.info.AudioTracks {
		track := C.x5_bink_audio_track(d.ptr, C.int(i))
		d.info.AudioTracks[i] = AudioTrack{StreamIndex: int(track.stream), ID: int(track.id), SampleRate: int(track.rate), Channels: int(track.channels)}
	}
	return d, nil
}

func (d *Decoder) Info() Info {
	result := d.info
	result.AudioTracks = slices.Clone(result.AudioTracks)
	return result
}

func (d *Decoder) result(ctx context.Context, rc C.int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := d.life.Err(); err != nil {
		return err
	}
	if d.input.err != nil {
		return d.input.err
	}
	if rc < 0 {
		return fmt.Errorf("Bink: %s", C.GoString(C.x5_bink_error(d.ptr)))
	}
	return nil
}

func (d *Decoder) Next(ctx context.Context) (Sample, error) {
	return d.NextInto(ctx, Sample{})
}

func (d *Decoder) NextInto(ctx context.Context, reuse Sample) (Sample, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ptr == nil {
		return Sample{}, fs.ErrClosed
	}
	if d.terminal != nil {
		return Sample{}, d.terminal
	}
	if err := ctx.Err(); err != nil {
		return Sample{}, err
	}
	var output C.x5_bink_sample
	join := interrupt(ctx, d.ptr)
	rc := C.x5_bink_next(d.ptr, &output)
	join()
	d.terminal = d.result(ctx, rc)
	if d.terminal == nil && rc == 0 {
		d.terminal = io.EOF
	}
	if d.terminal != nil {
		return Sample{}, d.terminal
	}
	result := Sample{Stream: Streams(output.kind), PTS: time.Duration(output.pts_ns)}
	if result.Stream == Video {
		result.RGBA = append(reuse.RGBA[:0], unsafe.Slice((*byte)(unsafe.Pointer(output.rgba)), int(output.count))...)
	} else {
		result.Stereo = append(reuse.Stereo[:0], unsafe.Slice((*float32)(unsafe.Pointer(output.stereo)), int(output.count))...)
	}
	return result, nil
}

func (d *Decoder) Close() error {
	d.cancel()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ptr == nil {
		return nil
	}
	d.join()
	C.x5_bink_destroy(d.ptr)
	d.ptr = nil
	d.handle.Delete()
	return d.file.Close()
}
