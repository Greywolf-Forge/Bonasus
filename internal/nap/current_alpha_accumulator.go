// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentAlphaAccumulatorReference struct{ value *currentAlphaAccumulator }

type currentAlphaAccumulator struct {
	process                   *EffectIssuer
	life                      currentAnimationLifetime
	derivedTerminal           *currentAlphaAccumulatorTerminal
	camera                    CurrentCameraReference
	head, tail                *currentAlphaListNode
	count, numItems, capacity uint32
	geometry                  *currentAlphaGeometryArray
	depths                    *currentAlphaDepthArray
	cursor                    uint32
	cursorKnown               bool
	honorNoSort, closestPoint uint8
}

func (p *EffectIssuer) NewCurrentAlphaAccumulator() (CurrentAlphaAccumulatorReference, error) {
	if p == nil || !p.geometryDataIDReady {
		return CurrentAlphaAccumulatorReference{}, unsupportedCurrent("AlphaAccumulator requires its initialized process")
	}
	return CurrentAlphaAccumulatorReference{value: &currentAlphaAccumulator{
		process: p, life: currentAnimationLifetime{kind: "NiAlphaAccumulator"}, honorNoSort: 1,
	}}, nil
}
func (r CurrentAlphaAccumulatorReference) IsNull() bool { return r.value == nil }
func (r CurrentAlphaAccumulatorReference) live() (*currentAlphaAccumulator, error) {
	if r.value == nil || r.value.life.terminal || r.value.life.retired {
		return nil, unsupportedCurrent("AlphaAccumulator has no live physical receiver")
	}
	return r.value, nil
}
func (r CurrentAlphaAccumulatorReference) ReferenceCount() (uint32, error) {
	if r.value == nil {
		return 0, errors.New("NULL AlphaAccumulator")
	}
	return r.value.life.references, nil
}
func (r CurrentAlphaAccumulatorReference) Retain() error {
	if r.value == nil {
		return nil
	}
	return r.value.life.retain()
}
func (r CurrentAlphaAccumulatorReference) Release() error {
	if r.value == nil {
		return nil
	}
	return r.value.release()
}
func (a *currentAlphaAccumulator) release() error {
	return a.life.release(a.finishTerminal)
}

type CurrentAlphaAccumulatorSlot struct {
	value               *currentAlphaAccumulator
	pending             *currentAlphaOwnerStore
	releasing, released bool
}
type currentAlphaOwnerStore struct {
	old, incoming *currentAlphaAccumulator
	phase         uint8
}

func (s *CurrentAlphaAccumulatorSlot) Borrow() CurrentAlphaAccumulatorReference {
	if s == nil {
		return CurrentAlphaAccumulatorReference{}
	}
	return CurrentAlphaAccumulatorReference{value: s.value}
}
func (s *CurrentAlphaAccumulatorSlot) finishStore() error {
	f := s.pending
	if f == nil {
		return nil
	}
	if f.phase == 0 {
		if f.old != nil {
			if err := f.old.release(); err != nil {
				return err
			}
		}
		f.phase = 1
	}
	if f.phase == 1 {
		s.value = f.incoming
		f.phase = 2
	}
	if f.phase == 2 {
		if f.incoming != nil {
			if err := f.incoming.life.retain(); err != nil {
				return err
			}
		}
		f.phase = 3
	}
	s.pending = nil
	return nil
}
func (s *CurrentAlphaAccumulatorSlot) Set(r CurrentAlphaAccumulatorReference) error {
	if s == nil || s.released || s.releasing {
		return unsupportedCurrent("AlphaAccumulator owner location is unavailable")
	}
	if err := s.finishStore(); err != nil {
		return err
	}
	if s.value == r.value {
		return nil
	}

	s.pending = &currentAlphaOwnerStore{old: s.value, incoming: r.value}
	return s.finishStore()
}
func (s *CurrentAlphaAccumulatorSlot) Clear() error {
	return s.Set(CurrentAlphaAccumulatorReference{})
}

func (s *CurrentAlphaAccumulatorSlot) Release() error {
	if s == nil {
		return errors.New("nil AlphaAccumulator owner location")
	}
	if s.released {
		return nil
	}
	if err := s.finishStore(); err != nil {
		return err
	}
	s.releasing = true
	if s.value != nil {
		if err := s.value.release(); err != nil {
			return err
		}
	}
	s.released = true
	return nil
}

func (r CurrentAlphaAccumulatorReference) Begin(camera CurrentCameraReference) error {
	a, err := r.live()
	if err != nil {
		return err
	}
	a.camera = camera
	return nil
}
func (r CurrentAlphaAccumulatorReference) BeginEmbedded(camera *CurrentEmbeddedCamera) error {
	var borrowed CurrentCameraReference
	if camera != nil {
		borrowed.av = camera.av
	}
	return r.Begin(borrowed)
}

type CurrentAccumulatorGeometry struct {
	reference CurrentAVReference
	span      CurrentCullProjection
}

func (g CurrentAccumulatorGeometry) Reference() CurrentAVReference { return g.reference }
func (g CurrentAccumulatorGeometry) Ordinal() int {
	if g.span.IsZero() {
		return -1
	}
	return g.span.first
}

func (g CurrentAccumulatorGeometry) DrawObject() (CurrentDrawObject, CurrentCullProjection, error) {
	item, err := g.span.Row(0)
	if err != nil {
		return CurrentDrawObject{}, CurrentCullProjection{}, err
	}
	tree, object, err := g.reference.Resolve()
	if err != nil {
		return CurrentDrawObject{}, CurrentCullProjection{}, err
	}
	if item.Object != object {
		return CurrentDrawObject{}, CurrentCullProjection{}, unsupportedCurrent("accumulator draw occurrence changed namespace")
	}
	if err := g.span.validateItem(tree, item); err != nil {
		return CurrentDrawObject{}, CurrentCullProjection{}, err
	}
	return item, g.span, nil
}

type CurrentAccumulatorRenderer struct {
	known bool
	draw  func(CurrentAccumulatorGeometry) error
}

func PresentCurrentAccumulatorRenderer(draw func(CurrentAccumulatorGeometry) error) (CurrentAccumulatorRenderer, error) {
	if draw == nil {
		return CurrentAccumulatorRenderer{}, errors.New("present renderer requires its Geometry v78 receiver")
	}
	return CurrentAccumulatorRenderer{known: true, draw: draw}, nil
}
func NullCurrentAccumulatorRenderer() CurrentAccumulatorRenderer {
	return CurrentAccumulatorRenderer{known: true}
}
func (r CurrentAccumulatorRenderer) drawGeometry(g CurrentAccumulatorGeometry) (bool, error) {
	if !r.known || r.draw == nil {
		return false, unsupportedCurrent("reached Geometry v78 lacks its captured renderer receiver")
	}
	if _, err := currentExplicitStateGeometry(g.reference); err != nil {
		return false, err
	}
	return true, r.draw(g)
}

type CurrentAlphaAccumulatorError struct {
	cause error
	frame currentAlphaCall
}
type currentAlphaCall interface{ run() error }

func (e *CurrentAlphaAccumulatorError) Error() string {
	if e == nil || e.cause == nil {
		return "CURRENT AlphaAccumulator stopped"
	}
	return "CURRENT AlphaAccumulator stopped: " + e.cause.Error()
}
func (e *CurrentAlphaAccumulatorError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
func (e *CurrentAlphaAccumulatorError) Resume() error {
	if e == nil || e.frame == nil {
		return errors.New("missing AlphaAccumulator call frame")
	}
	return e.frame.run()
}
func currentAlphaStopped(frame currentAlphaCall, cause error) error {
	return &CurrentAlphaAccumulatorError{cause: cause, frame: frame}
}
func currentAlphaDraw(renderer CurrentAccumulatorRenderer, g CurrentAccumulatorGeometry, pending *error) error {
	var err error
	if *pending != nil {
		next, ok := (*pending).(interface{ Resume() error })
		if !ok {
			return *pending
		}
		err = next.Resume()
	} else {
		entered, callErr := renderer.drawGeometry(g)
		if !entered {
			return callErr
		}
		err = callErr
	}
	*pending = err
	return err
}
