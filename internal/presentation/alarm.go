package presentation

import (
	"errors"
	"math"
	"time"
)

type Alarm struct {
	hour, minute int32
	enabled      bool
}

func NewAlarm() *Alarm         { return &Alarm{hour: -1, minute: -1} }
func (a *Alarm) Enabled() bool { return a.enabled }
func (a *Alarm) Clear()        { a.hour, a.minute, a.enabled = -1, -1, false }
func (a *Alarm) Arm(now time.Time, hours, minutes int32) error {
	h, m := int64(now.Hour())+int64(hours), int64(now.Minute())+int64(minutes)
	if h > math.MaxInt32 || m > math.MaxInt32 {
		return errors.New("alarm offset exceeds signed BTS range")
	}
	if m >= 60 {
		h += m / 60
		m %= 60
	}
	if h > math.MaxInt32 {
		return errors.New("alarm carry exceeds signed BTS range")
	}
	if h >= 24 {
		h -= 24
	}
	a.hour, a.minute, a.enabled = int32(h), int32(m), true
	return nil
}
func (a *Alarm) Remaining(now time.Time) (int32, int32) {
	if a.hour < 0 || a.minute < 0 {
		return 0, 0
	}
	h, m := a.hour-int32(now.Hour()), a.minute-int32(now.Minute())
	if h < 0 {
		h += 24
	}
	if m < 0 {
		h--
		m += 60
	}
	return h, m
}
func (a *Alarm) Due(now time.Time) bool {
	return a.enabled && a.hour == int32(now.Hour()) && a.minute == int32(now.Minute())
}
