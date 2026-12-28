package gfc

import "errors"

type showTimer struct {
	started, duration uint32
}

type screenTimers struct {
	now     func() uint32
	done    func(int32) error
	active  map[uint64]showTimer
	pending map[uint64]showTimer
}

func (o *Owner) BindScreenTimer(now func() uint32, done func(int32) error) {
	o.showTimers.now, o.showTimers.done = now, done
}

func (t *screenTimers) timer(handle uint64) showTimer {
	if v, ok := t.pending[handle]; ok {
		return v
	}
	return t.active[handle]
}

func (t *screenTimers) write(handle uint64, v showTimer) {
	if t.pending == nil {
		t.pending = make(map[uint64]showTimer)
	}
	t.pending[handle] = v
}

func (t *screenTimers) clear(handle uint64) {
	if t.timer(handle).started != 0 {
		t.write(handle, showTimer{})
	}
}

func (t *screenTimers) set(handle uint64, duration int32) error {

	if duration == 0 {
		t.clear(handle)
		return nil
	}
	if t.now == nil || t.done == nil {
		return errors.New("GFC screen timer has no bound application clock or notification receiver")
	}
	t.write(handle, showTimer{t.now(), uint32(duration)})
	return nil
}

func (t *screenTimers) finish(success bool) {
	if success {
		for handle, v := range t.pending {
			if v.started == 0 {
				delete(t.active, handle)
				continue
			}
			if t.active == nil {
				t.active = make(map[uint64]showTimer)
			}
			t.active[handle] = v
		}
	}
	t.pending = nil
}

func (t *screenTimers) poll(s *Screen) error {
	v := t.timer(s.handle)
	if v.started == 0 || t.now()-v.started <= v.duration {
		return nil
	}

	if s.ID >= 0 {
		if err := t.done(s.ID); err != nil {
			return err
		}
	}
	t.clear(s.handle)
	return nil
}
