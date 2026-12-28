package gfc

import (
	"sync"
	"time"
)

type screenInterval struct {
	activation uint64
	elapsed    time.Duration
}
type ScreenTick struct {
	source    *frameSource
	intervals map[uint64]screenInterval
	sequence  uint64
}

func (t ScreenTick) Sequence() uint64 { return t.sequence }

type ScreenClock struct {
	mu       sync.Mutex
	ready    chan struct{}
	pending  ScreenTick
	sequence uint64
}

func NewScreenClock() *ScreenClock            { return &ScreenClock{ready: make(chan struct{}, 1)} }
func (c *ScreenClock) Ready() <-chan struct{} { return c.ready }

func (c *ScreenClock) Sequence() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sequence
}

func (c *ScreenClock) Advance(f *Frame, d time.Duration) {
	if d <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sequence++
	if f == nil {
		c.pending = ScreenTick{sequence: c.sequence}
		c.wake()
		return
	}
	if c.pending.source != f.source {
		c.pending = ScreenTick{source: f.source}
	}
	c.pending.sequence = c.sequence
	for handle, previous := range c.pending.intervals {
		activation, live := frameTimeActivation(f, handle)
		if !live || activation != previous.activation {
			delete(c.pending.intervals, handle)
		}
	}
	for handle, s := range f.screens {
		if !s.Active {
			continue
		}
		if c.pending.intervals == nil {
			c.pending.intervals = make(map[uint64]screenInterval)
		}
		previous := c.pending.intervals[handle]
		c.pending.intervals[handle] = screenInterval{s.activation, previous.elapsed + d}
	}
	dtime := d
	for handle, d := range f.dialogs {
		if d.Native == nil || !d.Native.Timed || !d.enabled() {
			continue
		}
		if c.pending.intervals == nil {
			c.pending.intervals = make(map[uint64]screenInterval)
		}
		previous := c.pending.intervals[handle]
		c.pending.intervals[handle] = screenInterval{d.Native.timeActivation, previous.elapsed + dtime}
	}
	c.wake()
}
func (c *ScreenClock) wake() {
	select {
	case c.ready <- struct{}{}:
	default:
	}
}
func (c *ScreenClock) Take() ScreenTick {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.ready:
	default:
	}
	v := c.pending
	c.pending = ScreenTick{}
	return v
}
func (o *Owner) VisitTimedScreens(t ScreenTick, visit func(int32, float32) error) error {
	f := o.view.Load()
	if f == nil || t.source != f.source {
		return nil
	}
	return o.visitScreens(func(s *Screen) error {
		dt := t.intervals[s.handle]
		if dt.activation != s.activation || dt.elapsed <= 0 {
			return nil
		}

		if err := o.showTimers.poll(s); err != nil {
			return err
		}
		seconds := float32(dt.elapsed.Seconds())

		if s.mainSlot && s.Minimap.surface != nil {
			if err := o.advanceMinimap(s.Minimap, seconds); err != nil {
				return err
			}
		}
		if s.ID >= 0 {
			if err := visit(s.ID, seconds); err != nil {
				return err
			}
		}

		if m := o.privateModels; m != nil {
			if err := m.Advance(m.frame, s.handle, seconds); err != nil {
				m.failure = err
				return o.activity.reject(err)
			}
		}
		if s.Ship != nil {
			return o.advanceShip(s.handle, s.activation, seconds)
		}
		return nil
	})
}

func frameTimeActivation(f *Frame, id uint64) (uint64, bool) {
	if s := f.screens[id]; s != nil && s.Active {
		return s.activation, true
	}
	if d := f.dialogs[id]; d != nil && d.Native != nil && d.Native.Timed && d.enabled() {
		return d.Native.timeActivation, true
	}
	return 0, false
}
