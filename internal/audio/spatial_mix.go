//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

package audio

/*
#include "spatial_room.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"
)

type spatialSample struct {
	row            *driverRow
	ordinal        int32
	externalGain   float32
	fade           voiceFade
	handle         int32
	delay          *delayedVoice
	retired        chan struct{}
	audio          pcm
	voice          spatialVoice
	category       int
	base           float32
	phase, step    uint64
	repeat         bool
	volume, target float32
	ramp           int
	started        bool
}
type spatialDevice struct {
	stream    *deviceStream
	room      unsafe.Pointer
	rate      int
	epoch     uint64
	voices    []*spatialSample
	onRetire  func(int32)
	mix, send []float32
}

const spatialQuantum = 512

func (v *spatialSample) levels(p *ListenerPose, mix Mix) (gain, left, right float32) {
	category, muted := mix.category(v.category)
	if muted || p == nil {
		return 0, 0, 0
	}
	var d [3]float64
	var squared float64
	for axis, eye := range p.Eye {
		position := v.voice.Position[axis]
		if v.voice.Relative {
			position = float32(eye + position)
		}
		d[axis] = float64(position) - float64(eye)
		squared += d[axis] * d[axis]
	}
	q, near, far := float32(squared), v.voice.Radius, v.voice.Cutoff
	n2, f2 := near*near, far*far
	core := v.base
	if q > f2 {
		return 0, 0, 0
	}
	if q > n2 && f2 != n2 {
		core = float32(float64(core) - (float64(q)-float64(n2))/(float64(f2)-float64(n2)))
	}
	distance := math.Sqrt(squared)
	attenuation := float32(1)
	if distance > float64(near)+.0001 {
		attenuation = float32(float64(near) / distance)
	}
	gain = stereoSampleGain(v.fade.apply(max(core, 0)*v.externalGain*category)) * attenuation
	if distance <= .0001 {
		return gain, 1, 1
	}
	var x, z float64
	for axis, delta := range d {
		x += delta * float64(p.Right[axis])
		z += delta * float64(p.Forward[axis])
	}
	x /= distance
	z /= distance
	coverage := func(c float64) float64 {
		if c >= .9999 {
			return math.Pi
		}
		if c <= -.9999 {
			return 0
		}
		return math.Acos(-c)
	}
	l, r, b := coverage((z-x)*math.Sqrt(.5)), coverage((z+x)*math.Sqrt(.5)), coverage(-z)
	total := l + r + b
	rear := math.Sqrt(b/total) / 6
	return gain, float32(math.Sqrt(l/total) + rear), float32(math.Sqrt(r/total) + rear)
}
func (d *spatialDevice) closeStream() {
	if d.stream != nil {
		d.stream.close()
		d.stream = nil
	}
}
func (d *spatialDevice) close() {
	d.closeStream()
	if d.room != nil {
		C.x5_room_delete(d.room)
		d.room = nil
	}
	for _, v := range d.voices {
		d.release(v)
	}
	d.voices = nil
}

func (d *spatialDevice) release(v *spatialSample) {
	v.row.release()
	v.row = nil
	if d.onRetire != nil {
		d.onRetire(v.handle)
	}
	if v.retired != nil {
		close(v.retired)
		v.retired = nil
	}
}

func (d *spatialDevice) find(handle int32) *spatialSample {
	for _, v := range d.voices {
		if v.handle == handle {
			return v
		}
	}
	return nil
}

func (d *spatialDevice) retire(handle int32) bool {
	for i, v := range d.voices {
		if v.handle == handle {
			d.release(v)
			copy(d.voices[i:], d.voices[i+1:])
			d.voices[len(d.voices)-1] = nil
			d.voices = d.voices[:len(d.voices)-1]
			return true
		}
	}
	return false
}

func (v *spatialSample) place(pos [3]float32) {
	v.voice.Position = pos
	v.voice.Relative = false
}

func (v *spatialSample) prepare(selected clip, data pcm, pose *ListenerPose, cfg spatialMixConfig, first bool) error {
	source := *selected.spatial
	if first {
		v.externalGain = 1
		if pose == nil {
			return contentRefusal{errors.New("no applied world-camera listener")}
		}
		if !source.Relative {
			pos, err := wrapSource(source.Position, *pose)
			if err != nil {
				return contentRefusal{err}
			}
			source.Position = pos
		}
	} else if !source.Relative {
		source.Position = v.voice.Position
	}
	if data.channels != 1 && data.channels != 2 {
		return contentRefusal{fmt.Errorf("unavailable spatial PCM channel count %d", data.channels)}
	}
	rate := int64(data.rate) + int64(source.Pitch)
	if rate <= 0 {
		rate = int64(data.rate)
	}
	if cfg.Err != nil {
		return contentRefusal{cfg.Err}
	}
	if cfg.Rate <= 0 || uint64(cfg.Rate) > math.MaxUint32 || rate > math.MaxInt64/65536 {
		return contentRefusal{errors.New("unrepresentable audio driver rate")}
	}
	step := uint64(rate) * 65536 / uint64(cfg.Rate)
	if step == 0 {
		return contentRefusal{errors.New("sample advance below original fixed-point step")}
	}

	v.audio, v.voice, v.base, v.step = data, source, selected.gain, step
	v.repeat = selected.loop && v.delay == nil
	v.phase, v.volume, v.target, v.ramp, v.started = 0, 0, 0, 0, false
	return nil
}

func (d *spatialDevice) activate(conn *playbackDevice, wait waitForDevice, sample *spatialSample, cfg spatialMixConfig) error {
	v := sample.voice
	if d.mix == nil {
		d.mix = make([]float32, 2*spatialQuantum)
		d.send = make([]float32, 2*spatialQuantum)
	}
	if d.room == nil && cfg.Effect >= 0 && v.Wet != 0 {
		var reason [256]C.char
		d.room = C.x5_room_new(C.int(cfg.Effect), C.uint32_t(cfg.Rate), spatialQuantum, C.uint64_t(d.epoch*1000/uint64(cfg.Rate)), &reason[0], 256)
		if d.room == nil {
			return contentRefusal{errors.New(C.GoString(&reason[0]))}
		}
	}
	if v.Wet != 0 && d.room == nil {
		return contentRefusal{errors.New("no active stereo room for wet spatial voice")}
	}
	if d.stream != nil {
		d.stream.cancelDrain()
	} else {
		stream, err := conn.stream("BonasusX5 spatial audio", cfg.Rate, 2, 1, floatPCM, false)
		if err != nil {
			return err
		}
		d.stream = stream
		if err := wait(stream.ready); err != nil {
			d.closeStream()
			return err
		}
	}
	d.rate = cfg.Rate
	if d.room != nil {
		C.x5_room_start(d.room, C.float(v.Wet), C.uint64_t(d.epoch*1000/uint64(d.rate)))
	}
	if sample.delay != nil {
		sample.delay.phase = delayPlaying
	}
	return nil
}
func (d *spatialDevice) pump(pose *ListenerPose, mix Mix) (retired int, err error) {
	if d.stream == nil {
		return 0, nil
	}
	if err := requireReady(d.stream); err != nil {
		return 0, err
	}
	if d.stream.draining() {
		done, err := d.stream.drained()
		if done {
			d.closeStream()
		}
		return 0, err
	}
	room := d.room
	size, err := d.stream.writable()
	if err != nil {
		return 0, err
	}
	for left := int(size) / 8; left > 0; {
		n := min(spatialQuantum, left)
		left -= n
		now := C.uint64_t(d.epoch * 1000 / uint64(d.rate))
		dry, send := d.mix[:2*n], d.send[:2*n]
		clear(dry)
		if room != nil && C.x5_room_begin(room, C.size_t(n), now) == 0 {
			return retired, errors.New("shared room rejected PCM block")
		}
		live := d.voices[:0]
		hadVoice, stillPlaying := false, false
		for _, v := range d.voices {
			if !v.delay.playing() {
				live = append(live, v)
				continue
			}
			hadVoice = true
			clear(send)
			gain, l, r := v.levels(pose, mix)
			if !v.started {
				v.volume, v.target, v.started = gain, gain, true
			} else if v.target != gain {
				v.target = gain
				v.ramp = 32
			}
			count := uint64(len(v.audio.samples) / int(v.audio.channels))
			read := 0
			for ; read < n; read++ {
				index := v.phase >> 16
				if index >= count {
					if !v.repeat {
						break
					}
					v.phase %= (count << 16)
					index = v.phase >> 16
				}
				i := int(index) * int(v.audio.channels)
				a := float32(v.audio.samples[i]) / 32768
				b := a
				if v.audio.channels == 2 {
					b = float32(v.audio.samples[i+1]) / 32768
				}
				if v.ramp > 0 {
					v.volume += (v.target - v.volume) / float32(v.ramp)
					v.ramp--
				}
				send[2*read], send[2*read+1] = a, b
				dry[2*read] += a * v.volume * l * v.voice.Dry
				dry[2*read+1] += b * v.volume * r * v.voice.Dry
				v.phase += v.step
			}
			if room != nil && read > 0 && v.voice.Wet > 0 {
				scale := gain
				if v.audio.channels == 1 {
					scale *= .5 * float32(math.Sqrt(.5))
				}
				if C.x5_room_send(room, (*C.float)(unsafe.Pointer(&send[0])), C.size_t(n), C.float(gain), C.float(v.voice.Wet), C.float(scale), now) == 0 {
					return retired, errors.New("shared room rejected source")
				}
			}
			if v.repeat || v.phase>>16 < count {
				stillPlaying = true
				live = append(live, v)
			} else if v.delay != nil {
				v.delay.phase = delayFinished
				live = append(live, v)
			} else {
				d.release(v)
				retired++
			}
		}
		clear(d.voices[len(live):])
		d.voices = live
		active := C.int(0)
		if room != nil {
			fractional := C.int(0)
			if hadVoice {
				fractional = 1
			}
			active = C.x5_room_finish(room, (*C.float)(unsafe.Pointer(&dry[0])), C.size_t(n), fractional)
			if active < 0 {
				return retired, errors.New("shared room could not finish PCM block")
			}
		}
		if err := d.stream.write(unsafe.Pointer(&dry[0]), len(dry)*4); err != nil {
			return retired, err
		}
		d.epoch += uint64(n)
		if !stillPlaying && active == 0 {
			if err := d.stream.startDrain(); err != nil {
				return retired, err
			}
			break
		}
	}
	return retired, nil
}
