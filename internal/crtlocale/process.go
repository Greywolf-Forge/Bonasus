// SPDX-License-Identifier: MIT

package crtlocale

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"sync"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/native32"
)

var (
	ErrUnbound        = errors.New("CRT locale process is not initialized")
	ErrClosed         = errors.New("CRT locale owner is closed")
	ErrWrongThread    = errors.New("CRT locale binding belongs to another OS thread")
	ErrForeignAddress = errors.New("CRT address has no matching owned native32 storage")
	ErrThreadsLive    = errors.New("CRT process still has live thread bindings")
	ErrOtherPTDState  = errors.New("CRT PTD +60 producer is not bound")
	ErrCTypeHistory   = errors.New("CRT setlocale(LC_CTYPE,C) current-name history is not closed")
)

const localeBytes = 0x54
const ptdBytes = 0x8c

type Process struct {
	mu                         sync.Mutex
	blocks                     []*block
	globals, current, initial  *native32.Allocation
	mbCurrent, mbGlobals       *native32.Allocation
	origin                     *ProcessOrigin
	staticFields, staticThread *native32.Allocation
	ctypeName, staticCName     *native32.Allocation
	threads                    map[int]*Thread
	ready, closed              bool
	failure                    error
}

type Thread struct {
	process   *Process
	id        int
	slot, ptd *native32.Allocation
	closed    bool
}

type stateView struct {
	thread *Thread
	memory *native32.Allocation
	offset int
}

var _ fstring.MultibyteConversionState = (*stateView)(nil)

func NewControlledCProcess() (*Process, error) {
	p := &Process{threads: make(map[int]*Thread)}
	err := p.initializeC()
	if err != nil {
		return p, err
	}
	p.ready = true
	return p, nil
}

func (p *Process) initializeC() error {
	var err error
	if p.globals, err = p.allocate(localeBytes, true); err != nil {
		return err
	}
	if p.current, err = p.allocate(4, false); err != nil {
		return err
	}

	if p.mbCurrent, err = p.allocate(4, true); err != nil {
		return err
	}
	if p.initial, err = p.allocate(localeBytes, false); err != nil {
		return err
	}
	if p.ctypeName, err = p.allocate(4, false); err != nil {
		return err
	}
	if p.staticCName, err = p.allocate(2, false); err != nil {
		return err
	}
	if err = p.staticCName.WriteAt(0, []byte{'C', 0}); err != nil {
		return err
	}
	name, err := address(p.staticCName)
	if err != nil {
		return err
	}
	if err = write32(p.ctypeName, 0, name); err != nil {
		return err
	}

	if p.staticFields, err = p.allocate(0x28, false); err != nil {
		return err
	}
	if p.staticThread, err = p.allocate(1, false); err != nil {
		return err
	}
	classification, err := p.allocate(512, false)
	if err != nil {
		return err
	}
	timePrefix, err := p.allocate(0xb8, false)
	if err != nil {
		return err
	}
	if err = write32(timePrefix, 0xb4, 0); err != nil {
		return err
	}
	for _, at := range []int{0x24, 0x28} {
		if err = write32(p.globals, at, 1); err != nil {
			return err
		}
	}
	for _, field := range []struct {
		at     int
		memory *native32.Allocation
	}{{0x38, p.staticFields}, {0x48, classification}, {0x4c, timePrefix}} {
		pointer, err := address(field.memory)
		if err != nil {
			return err
		}
		if err = write32(p.globals, field.at, pointer); err != nil {
			return err
		}
	}
	for at := 0; at < localeBytes; at += 4 {
		value, err := p.globals.Read32LE(at)
		if err != nil {
			return err
		}
		if err = write32(p.initial, at, value); err != nil {
			return err
		}
	}
	if err = write32(p.initial, 0, 1); err != nil {
		return err
	}
	pointer, err := address(p.initial)
	if err != nil {
		return err
	}
	return write32(p.current, 0, pointer)
}

func (p *Process) check() error {
	if p == nil || !p.ready {
		return ErrUnbound
	}
	if p.closed {
		return ErrClosed
	}
	return p.failure
}

func (p *Process) stop(err error) error {
	if err != nil && p.failure == nil {
		p.failure = err
	}
	return err
}

func (p *Process) CurrentThread() (*Thread, error) {
	if p == nil {
		return nil, ErrUnbound
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.currentThreadLocked()
}

func (p *Process) currentThreadLocked() (*Thread, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	id := platform.ThreadID()
	old := p.threads[id]
	if old != nil && !old.closed {
		return old, nil
	}
	t := &Thread{process: p, id: id}
	var err error
	if old != nil {
		t.slot = old.slot
	} else {
		t.slot, err = p.allocate(4, true)
		if err != nil {
			return nil, p.stop(err)
		}
	}
	t.ptd, err = p.allocate(ptdBytes, true)
	if err != nil {
		return nil, p.stop(err)
	}
	pointer, err := address(t.ptd)
	if err != nil {
		return nil, p.stop(err)
	}
	if err = write32(t.slot, 0, pointer); err != nil {
		return nil, p.stop(err)
	}
	p.threads[id] = t
	sentinel, err := address(p.staticThread)
	if err != nil {
		return t, p.stop(err)
	}
	for _, field := range []struct {
		at    int
		value uint32
	}{{0x54, sentinel}, {0x14, 1}, {0, uint32(id)}, {4, ^uint32(0)}} {
		if err = write32(t.ptd, field.at, field.value); err != nil {
			return t, p.stop(err)
		}
	}
	return t, nil
}

func (t *Thread) check() error {
	if t == nil || t.process == nil {
		return ErrUnbound
	}
	if err := t.process.check(); err != nil {
		return err
	}
	if t.closed || t.process.threads[t.id] != t {
		return ErrClosed
	}
	if platform.ThreadID() != t.id {
		return ErrWrongThread
	}
	return nil
}

func (t *Thread) BorrowMultibyteConversionState() (fstring.MultibyteConversionState, error) {
	if t == nil || t.process == nil {
		return nil, ErrUnbound
	}
	p := t.process
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := t.check(); err != nil {
		return nil, err
	}
	pointer, err := t.slot.Read32LE(0)
	if err != nil {
		return nil, p.stop(err)
	}
	expected, err := address(t.ptd)
	if err != nil {
		return nil, p.stop(err)
	}
	if pointer != expected {
		return nil, p.stop(ErrForeignAddress)
	}
	selected, err := t.update()
	if err != nil {
		return nil, p.stop(err)
	}
	a, offset, err := p.resolve(selected, 1)
	if err != nil {
		return nil, p.stop(err)
	}
	return &stateView{thread: t, memory: a, offset: offset}, nil
}

func (v *stateView) ReadMultibyteMode() (uint32, error) {
	if v == nil || v.thread == nil || v.thread.process == nil {
		return 0, ErrUnbound
	}
	p := v.thread.process
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := v.thread.check(); err != nil {
		return 0, err
	}
	return v.memory.Read32LE(v.offset + 0x14)
}

func (t *Thread) update() (uint32, error) {
	p := t.process
	old, err := t.ptd.Read32LE(0x64)
	if err != nil {
		return 0, err
	}
	current, err := p.current.Read32LE(0)
	if err != nil {
		return 0, err
	}
	if old == current {
		return old, nil
	}
	if old != 0 {
		if err = p.dropReferences(old, true); err != nil {
			return 0, err
		}
	}
	current, err = p.current.Read32LE(0)
	if err != nil {
		return 0, err
	}
	if err = write32(t.ptd, 0x64, current); err != nil {
		return 0, err
	}
	if err = p.retainCurrent(); err != nil {
		return 0, err
	}
	if old != 0 {
		count, err := p.read(old, 0)
		if err != nil {
			return 0, err
		}
		if count == 0 {
			initial, err := address(p.initial)
			if err != nil {
				return 0, err
			}
			if old != initial {
				if err = p.releaseState(old); err != nil {
					return 0, err
				}
			}
		}
	}
	return t.ptd.Read32LE(0x64)
}

func (t *Thread) SetCTypeC() (uint32, error) {
	if t == nil || t.process == nil {
		return 0, ErrUnbound
	}
	p := t.process
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := t.check(); err != nil {
		return 0, err
	}
	next, err := p.allocate(localeBytes, false)
	if err != nil {
		return 0, p.stop(err)
	}
	name, err := p.ctypeName.Read32LE(0)
	if err != nil {
		return 0, p.stop(err)
	}

	for at, want := range []byte{'C', 0} {
		memory, offset, err := p.resolve(name+uint32(at), 1)
		if err != nil {
			return 0, p.stop(err)
		}
		var value [1]byte
		if err = memory.ReadAt(offset, value[:]); err != nil {
			return 0, p.stop(err)
		}
		if value[0] != want {
			return 0, p.stop(ErrCTypeHistory)
		}
	}
	if err = p.publishCurrent(t, next); err != nil {
		return 0, p.stop(err)
	}
	return name, nil
}

func (p *Process) publishCurrent(t *Thread, next *native32.Allocation) error {
	if err := write32(next, 0, 0); err != nil {
		return err
	}
	for at := 4; at < localeBytes; at += 4 {
		value, err := p.globals.Read32LE(at)
		if err != nil {
			return err
		}
		if err = write32(next, at, value); err != nil {
			return err
		}
	}
	old, err := p.current.Read32LE(0)
	if err != nil {
		return err
	}
	count, err := p.read(old, 0)
	if err != nil {
		return err
	}
	initial, err := address(p.initial)
	if err != nil {
		return err
	}
	if count == 0 && old != initial {
		if err = p.releaseState(old); err != nil {
			return err
		}
	}
	pointer, err := address(next)
	if err != nil {
		return err
	}
	if err = write32(p.current, 0, pointer); err != nil {
		return err
	}
	_, err = t.update()
	return err
}

func (t *Thread) Close() error {
	if t == nil || t.process == nil {
		return ErrUnbound
	}
	p := t.process
	p.mu.Lock()
	defer p.mu.Unlock()
	if t.closed {
		return nil
	}
	if err := t.check(); err != nil {
		return err
	}
	err := t.close()
	if err != nil {
		return p.stop(err)
	}
	t.closed = true
	return nil
}

func (t *Thread) close() error {
	p := t.process
	for _, at := range []int{0x24, 0x2c, 0x34, 0x3c, 0x44, 0x48} {
		pointer, err := t.ptd.Read32LE(at)
		if err != nil {
			return err
		}
		if pointer != 0 {
			if err = p.free(pointer); err != nil {
				return err
			}
		}
	}
	pointer, err := t.ptd.Read32LE(0x54)
	if err != nil {
		return err
	}
	initial, err := address(p.staticThread)
	if err != nil {
		return err
	}
	if pointer != initial {
		if err = p.free(pointer); err != nil {
			return err
		}
	}
	if err = t.releaseMBInfo(); err != nil {
		return err
	}
	state, err := t.ptd.Read32LE(0x64)
	if err != nil {
		return err
	}
	if state != 0 {
		if err = p.dropReferences(state, false); err != nil {
			return err
		}
		current, err := p.current.Read32LE(0)
		if err != nil {
			return err
		}
		sentinel, err := address(p.initial)
		if err != nil {
			return err
		}
		if state != current && state != sentinel {
			count, err := p.read(state, 0)
			if err != nil {
				return err
			}
			if count == 0 {
				if err = p.releaseState(state); err != nil {
					return err
				}
			}
		}
	}
	pointer, err = address(t.ptd)
	if err != nil {
		return err
	}
	if err = p.free(pointer); err != nil {
		return err
	}
	return write32(t.slot, 0, 0)
}

func (p *Process) Close() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	if p.failure != nil {
		return p.failure
	}
	for _, t := range p.threads {
		if !t.closed {
			return ErrThreadsLive
		}
	}
	if err := p.releaseMappings(); err != nil {
		return fmt.Errorf("CRT model storage: %w", err)
	}
	p.closed = true
	return nil
}
