// SPDX-License-Identifier: MIT

package processinput

import (
	"errors"
	"fmt"
	"sync"
)

type Record struct {
	Modifiers uint32
	State     int32
	X, Y      int32
	InputType int32
}

const (
	Uninitialized int32  = -1
	Up            int32  = 0
	Down          int32  = 1
	Double        int32  = 2
	Control       uint32 = 1
	Alt           uint32 = 2
	Shift         uint32 = 4
)

func SourceModifiers(window uint32) uint32 {
	return window&^uint32(3) | (window&1)<<1 | (window&2)>>1
}

type Source interface {
	TickDWORD() (uint32, error)
	BeforeBatch() error
	PrepareBatch() (bool, error)
	BeforePressedPasses() error
	ProcessedCount() (int, error)
	ProcessedRecord(int) (Record, error)
	Dispatch(Record) error
	UpdatePointer() error
}

var ErrUpdateInProgress = errors.New("process input update is already in progress")

type Owner struct {
	mu       sync.Mutex
	updateMu sync.Mutex
	pressed  map[int32]Record
	lastTick uint32
	blocked  bool
}
type Status struct {
	Blocked      bool
	LastTick     uint32
	PressedCount int
}

func (o *Owner) Status() Status {
	o.mu.Lock()
	defer o.mu.Unlock()
	return Status{o.blocked, o.lastTick, len(o.pressed)}
}
func (o *Owner) Pressed(inputType int32) bool { _, ok := o.PressedRecord(inputType); return ok }
func (o *Owner) PressedRecord(inputType int32) (Record, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	r, ok := o.pressed[inputType]
	return r, ok
}
func (o *Owner) QueryEmpty() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.pressed) == 0
}

func (o *Owner) ClearPressed() { o.mu.Lock(); defer o.mu.Unlock(); o.pressed = nil }
func (o *Owner) Activate() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.blocked = false
	o.pressed = nil
}
func (o *Owner) Deactivate() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.blocked = true
}
func (o *Owner) ResumeWithoutClear() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.blocked = false
}

func (o *Owner) ObserveKey(r Record) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.blocked {
		return
	}
	switch r.State {
	case Down:
		o.retainFirstLocked(r)
	case Up:
		o.releaseLocked(r)
	}
}

func (o *Owner) retainFirst(r Record) {
	if r.State != Down && r.State != Double {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.retainFirstLocked(r)
}
func (o *Owner) retainFirstLocked(r Record) {
	if _, ok := o.pressed[r.InputType]; ok {
		return
	}
	if o.pressed == nil {
		o.pressed = make(map[int32]Record)
	}
	o.pressed[r.InputType] = r
}
func (o *Owner) release(r Record) {
	if r.State != Up && r.State != Double {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.releaseLocked(r)
}
func (o *Owner) releaseLocked(r Record) {
	delete(o.pressed, r.InputType)
	if len(o.pressed) == 0 {
		o.pressed = nil
	}
}
func processedCount(s Source) (int, error) {
	n, err := s.ProcessedCount()
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, errors.New("negative processed input count")
	}
	return n, nil
}

func (o *Owner) Update(s Source) error {
	if !o.updateMu.TryLock() {
		return ErrUpdateInProgress
	}
	defer o.updateMu.Unlock()
	state := o.Status()
	if state.Blocked {
		return nil
	}
	if s == nil {
		return errors.New("process input has no source")
	}
	now, err := s.TickDWORD()
	if err != nil {
		return fmt.Errorf("clock: %w", err)
	}
	var elapsed uint32
	if state.LastTick != 0 {
		elapsed = now - state.LastTick
	}
	if err = s.BeforeBatch(); err != nil {
		return fmt.Errorf("before batch: %w", err)
	}
	prepared, err := s.PrepareBatch()
	if err != nil {
		return fmt.Errorf("handoff: %w", err)
	}
	if prepared {
		if err = s.BeforePressedPasses(); err != nil {
			return fmt.Errorf("history: %w", err)
		}
		if err = o.passes(s); err != nil {
			return err
		}
	}
	if err = s.UpdatePointer(); err != nil {
		return fmt.Errorf("pointer: %w", err)
	}
	o.mu.Lock()
	o.lastTick = now
	if elapsed > 3000 {
		o.pressed = nil
	}
	o.mu.Unlock()
	return nil
}
func (o *Owner) passes(s Source) error {
	for i := 0; ; i++ {
		count, err := processedCount(s)
		if err != nil {
			return fmt.Errorf("prepass count: %w", err)
		}
		if i >= count {
			break
		}
		r, err := s.ProcessedRecord(i)
		if err != nil {
			return fmt.Errorf("prepass record: %w", err)
		}
		o.retainFirst(r)
	}
	limit, err := processedCount(s)
	if err != nil {
		return fmt.Errorf("dispatch bound: %w", err)
	}
	for i := 0; i < limit; i++ {
		count, err := processedCount(s)
		if err != nil {
			return fmt.Errorf("dispatch count: %w", err)
		}
		if i >= count {
			break
		}
		r, err := s.ProcessedRecord(i)
		if err != nil {
			return fmt.Errorf("dispatch record: %w", err)
		}
		if err = s.Dispatch(r); err != nil {
			return fmt.Errorf("dispatch: %w", err)
		}
	}

	count, err := processedCount(s)
	if err != nil {
		return fmt.Errorf("postpass initial count: %w", err)
	}
	for i := 0; i < count; i++ {
		current, err := processedCount(s)
		if err != nil {
			return fmt.Errorf("postpass count: %w", err)
		}
		if i >= current {
			break
		}
		r, err := s.ProcessedRecord(i)
		if err != nil {
			return fmt.Errorf("postpass record: %w", err)
		}
		o.release(r)
		count, err = processedCount(s)
		if err != nil {
			return fmt.Errorf("postpass tail count: %w", err)
		}
	}
	return nil
}
