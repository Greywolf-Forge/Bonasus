//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"
)

type sourceRendererClearState struct {
	packedARGB    uint32
	observed      bool
	depthBits     uint32
	depthObserved bool
}

type sourceRendererClearSnapshot struct {
	packedARGB uint32
	rgba       [4]float32
}

type sourceRendererClearOperands struct {
	packedARGB  uint32
	sourceDepth float32
	stencil     uint32
}

func (s *sourceRendererClearState) initialize() error {
	if s.observed || s.depthObserved {
		return errors.New("source renderer clear constructor was already reached")
	}

	s.packedARGB, s.observed = 0xff808080, true
	s.depthBits, s.depthObserved = 0x3f800000, true
	return nil
}

func (s *sourceRendererClearState) storeDepth(value uint32) {
	s.depthBits, s.depthObserved = value, true
}

func (s *sourceRendererClearState) currentOperands(stencil uint32, stencilObserved bool) (sourceRendererClearOperands, error) {
	if !s.observed || !s.depthObserved || !stencilObserved {
		return sourceRendererClearOperands{}, errors.New("source renderer current clear operands are unobserved")
	}
	return sourceRendererClearOperands{packedARGB: s.packedARGB,
		sourceDepth: math.Float32frombits(s.depthBits), stencil: stencil}, nil
}

func (w *Window) currentSourceRendererClearOperands() (sourceRendererClearOperands, error) {
	if err := w.check(); err != nil {
		return sourceRendererClearOperands{}, err
	}
	return w.sourceRendererClear.currentOperands(w.sourceRendererWord3E4, w.sourceRendererWord3E4Observed)
}

func sourceRendererClearSnapshotOf(packed uint32) sourceRendererClearSnapshot {
	return sourceRendererClearSnapshot{packedARGB: packed, rgba: [4]float32{
		float32((packed>>16)&255) / 255, float32((packed>>8)&255) / 255,
		float32(packed&255) / 255, float32(packed>>24) / 255,
	}}
}

func (s *sourceRendererClearState) snapshot() (sourceRendererClearSnapshot, error) {
	if !s.observed {
		return sourceRendererClearSnapshot{}, errors.New("source renderer current clear is unobserved")
	}
	return sourceRendererClearSnapshotOf(s.packedARGB), nil
}

func (s *sourceRendererClearState) store(raw [4]float32) (sourceRendererClearSnapshot, error) {
	if !s.observed {
		return sourceRendererClearSnapshot{}, errors.New("source renderer clear constructor is unbound")
	}
	var bytes [4]uint32
	for i, value := range raw {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) || value < 0 || value > 1 {
			return sourceRendererClearSnapshot{}, errors.New("source v4C clear conversion is qualified only for finite RGBA in [0,1]")
		}

		bytes[i] = uint32(float64(value) * 255)
	}
	s.packedARGB = bytes[3]<<24 | bytes[0]<<16 | bytes[1]<<8 | bytes[2]
	return sourceRendererClearSnapshotOf(s.packedARGB), nil
}

func (s *sourceRendererClearState) beginNormal7(raw [4]float32, begin func([4]float32) (bool, error)) (sourceRendererClearSnapshot, bool, error) {
	clear, err := s.store(raw)
	if err != nil {
		return sourceRendererClearSnapshot{}, false, err
	}
	accepted, err := begin(clear.rgba)
	return clear, accepted, err
}

func (p *GeometryResidency) SetRendererClearColor(raw [4]float32) error {
	if err := p.check(); err != nil {
		return err
	}
	_, err := p.w.sourceRendererClear.store(raw)
	return err
}

func (p *GeometryResidency) RendererClearColor() (packedARGB uint32, observed bool, err error) {
	if err = p.check(); err != nil {
		return 0, false, err
	}
	return p.w.sourceRendererClear.packedARGB, p.w.sourceRendererClear.observed, nil
}
