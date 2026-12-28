package presentation

import (
	"bonasusx5/internal/async"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

type CityTimeOperation uint8

const (
	CityTimeCreate CityTimeOperation = iota
	CityTimeSetup
	CityTimeVisible
	CityTimeRemove
	CityTimeDestroy
)

type CityTimeEvent struct {
	Serial       uint64
	Op           CityTimeOperation
	MissionTicks int32
	Visible      bool
}

type CityTimeFeed = async.Journal[CityTimeEvent]

type CityEntityTime struct {
	PoseTime, PoseDelta       float32
	PoseFrame                 uint64
	Time, VisibilityRemaining float32
	Displayed                 bool
	target                    bool
	MissionTicks              int32
	Advances                  uint64
}

func (c *CityEntityTime) advance(delta float32) error {

	t := float32(float64(c.Time) + float64(delta))
	remain := float64(c.VisibilityRemaining)
	if remain > 0 {
		remain -= float64(delta)
	}
	r := float32(remain)
	if math.IsNaN(float64(t)) || math.IsInf(float64(t), 0) || math.IsNaN(float64(r)) || math.IsInf(float64(r), 0) {
		return errors.New("nonfinite city Entity time")
	}
	if c.VisibilityRemaining > 0 && remain <= 0 {
		c.Displayed = c.target
	}
	c.Time = t
	c.VisibilityRemaining = r
	c.Advances++
	return nil
}

type CityEntityTimes struct {
	live       map[uint64]*CityEntityTime
	registered []*CityEntityTime
	mark       uint64
	clock      EngineFrameClock
	frame      uint64
	delta      float32
}

func (t *CityEntityTimes) Sync(f *CityTimeFeed, mark uint64) error {
	if mark == t.mark {
		return nil
	}
	events, e := f.TakeThrough(mark)
	if e != nil {
		return e
	}
	for _, v := range events {
		c := t.live[v.Serial]
		if v.Op == CityTimeCreate {
			if v.Serial == 0 || c != nil {
				return fmt.Errorf("duplicate city time allocation %d", v.Serial)
			}
			if t.live == nil {
				t.live = make(map[uint64]*CityEntityTime)
			}
			t.live[v.Serial] = new(CityEntityTime)
			continue
		}
		if c == nil {
			return fmt.Errorf("time event %d for retired city %d", v.Op, v.Serial)
		}
		switch v.Op {
		case CityTimeSetup:
			c.target = true
			c.MissionTicks = v.MissionTicks
			c.VisibilityRemaining = float32(float64(v.MissionTicks) * .25)
			t.registered = append(t.registered, c)
		case CityTimeVisible:
			c.Displayed = v.Visible
		case CityTimeRemove:
			if i := slices.Index(t.registered, c); i >= 0 {
				t.registered = slices.Delete(t.registered, i, i+1)
			}
		case CityTimeDestroy:
			t.registered = slices.DeleteFunc(t.registered, func(v *CityEntityTime) bool { return c == v })
			delete(t.live, v.Serial)
		default:
			return fmt.Errorf("unknown city time event %d", v.Op)
		}
	}
	t.mark = mark
	return nil
}

type EngineFrameClock struct{ stamp time.Time }

func (c *EngineFrameClock) Advance(now time.Time) (float32, error) {
	if !c.stamp.IsZero() && now.Before(c.stamp) {
		return 0, errors.New("Engine frame clock moved backwards")
	}
	if c.stamp.IsZero() {
		c.stamp = now
	}
	millis := now.Sub(c.stamp) / time.Millisecond
	c.stamp = c.stamp.Add(millis * time.Millisecond)
	return min(float32(millis)*.001, .25), nil
}
func (t *CityEntityTimes) Advance(now time.Time) error {
	delta, err := t.clock.Advance(now)
	if err != nil {
		return err
	}
	return t.AdvanceFrame(delta)
}
func (t *CityEntityTimes) AdvanceFrame(delta float32) error {
	t.delta = delta
	for _, v := range t.registered {
		if err := v.advance(t.delta); err != nil {
			return err
		}
	}
	t.frame++
	return nil
}

func (t *CityEntityTimes) AdvancePose(serial uint64) (float32, error) {
	c := t.live[serial]
	if c == nil {
		return 0, fmt.Errorf("pose for retired city %d", serial)
	}
	if c.PoseFrame == t.frame {
		return c.PoseTime, nil
	}
	next := float32(c.PoseTime + t.delta)
	if math.IsInf(float64(next), 0) {
		return 0, errors.New("nonfinite City pose time")
	}
	c.PoseDelta, c.PoseTime, c.PoseFrame = t.delta, next, t.frame
	return next, nil
}

type CityClockObservation struct {
	Frame      uint64
	Registered int
	FrameDelta float32
	CityEntityTime
}

func (t *CityEntityTimes) Read(serial uint64) (CityClockObservation, bool) {
	c := t.live[serial]
	if c == nil {
		return CityClockObservation{}, false
	}
	return CityClockObservation{Frame: t.frame, Registered: len(t.registered), FrameDelta: t.delta, CityEntityTime: *c}, true
}
