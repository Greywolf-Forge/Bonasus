// SPDX-License-Identifier: MIT
package presentation

import "errors"

func (p *PrivateSceneImagePool) Sweep(dt float32) error {
	if err := p.available(); err != nil {
		return err
	}
	f := &privateSceneImageSweep{pool: p, dt: dt}
	p.sweep = f
	return f.finish()
}

type privateSceneImageSweep struct {
	pool             *PrivateSceneImagePool
	dt               float32
	phase            uint8
	index            int
	retiring         *privateSceneImagePoolEntry
	pending, blocked error
	executing        bool
}

func (f *privateSceneImageSweep) stopped(err error) error {
	return &PrivateSceneImageError{operation: "sweep image pool", cause: err, resume: f.finish}
}
func (f *privateSceneImageSweep) stopRead(err error) error { f.blocked = err; return f.stopped(err) }
func (f *privateSceneImageSweep) finish() error {
	if f.phase == 2 {
		return nil
	}
	if f.executing || f.pool.sweep != f {
		return errors.New("private pool sweep has no active captured call")
	}
	if f.blocked != nil {
		return f.stopped(f.blocked)
	}
	f.executing = true
	defer func() { f.executing = false }()
	if f.phase == 0 {
		for f.index < len(f.pool.entries) {
			e := f.pool.entries[f.index]
			if e == nil {
				return f.stopRead(errors.New("open private pool contains a retired entry"))
			}
			count, err := e.image.Borrow().ReferenceCount()
			if err != nil {
				return f.stopRead(err)
			}
			if count == 1 {
				remaining := float32(e.age - f.dt)
				if remaining > 0 {
					e.age = remaining
				} else {
					e.age = 0
				}
			} else {
				e.age = 5
			}
			f.index++
		}
		f.phase = 1
		f.index = 0
	}
	for f.index < len(f.pool.entries) {
		e := f.pool.entries[f.index]
		if f.retiring == nil && e != nil {
			count, err := e.image.Borrow().ReferenceCount()
			if err != nil {
				return f.stopRead(err)
			}
			if count != 1 || e.age != 0 {
				f.index++
				continue
			}
			f.retiring = e
		}
		if f.retiring != nil {
			if err := privateSceneImageCall(&f.pending, f.retiring.close); err != nil {
				return f.stopped(err)
			}
			f.retiring = nil
		}

		copy(f.pool.entries[f.index:], f.pool.entries[f.index+1:])
		f.pool.entries[len(f.pool.entries)-1] = nil
		f.pool.entries = f.pool.entries[:len(f.pool.entries)-1]
	}
	f.phase = 2
	f.pool.sweep = nil
	return nil
}

func (p *PrivateSceneImagePool) Close() error {
	if p == nil {
		return errors.New("nil private image pool")
	}
	if p.closed {
		return nil
	}
	if p.terminal != nil {
		return p.terminal.finish()
	}
	if err := p.available(); err != nil {
		return err
	}
	if len(p.callers) != 0 {
		return errors.New("private pool retains an unfinished target constructor")
	}
	p.terminal = &privateSceneImagePoolClose{pool: p}
	return p.terminal.finish()
}

type privateSceneImagePoolClose struct {
	pool      *PrivateSceneImagePool
	index     int
	pending   error
	executing bool
}

func (f *privateSceneImagePoolClose) finish() error {
	if f.pool.closed {
		return nil
	}
	if f.executing || f.pool.terminal != f {
		return errors.New("private pool terminal has no active captured call")
	}
	f.executing = true
	defer func() { f.executing = false }()
	for f.index < len(f.pool.entries) {
		if e := f.pool.entries[f.index]; e != nil {
			if err := privateSceneImageCall(&f.pending, e.close); err != nil {
				return &PrivateSceneImageError{operation: "close image pool", cause: err, resume: f.finish}
			}
			f.pool.entries[f.index] = nil
		}
		f.index++
	}
	f.pool.entries = nil
	f.pool.closed = true
	return nil
}
