// SPDX-License-Identifier: MIT
package presentation

import (
	"sync"
	"sync/atomic"
	"time"

	"bonasusx5/internal/pc24"
)

type processPresentationCounter struct {
	once    sync.Once
	started atomic.Bool
	anchor  time.Time
}

var processPresentationTime processPresentationCounter

func (c *processPresentationCounter) sample(now func() time.Time) float32 {
	c.once.Do(func() {
		c.anchor = now()
		c.started.Store(true)
	})

	return pc24.CounterSeconds(now().Sub(c.anchor).Nanoseconds(), int64(time.Second))
}

func (c *processPresentationCounter) observe(now func() time.Time) (float32, bool) {
	if !c.started.Load() {
		return 0, false
	}
	return pc24.CounterSeconds(now().Sub(c.anchor).Nanoseconds(), int64(time.Second)), true
}

func ProcessPresentationSeconds() float32 {
	return processPresentationTime.sample(time.Now)
}

func ObserveProcessPresentationSeconds() (float32, bool) {
	return processPresentationTime.observe(time.Now)
}

func HighlightAlpha(seconds float32, selected, hovered bool) float32 {
	if !selected {
		if hovered {
			return .5
		}
		return 0
	}
	if hovered {
		return 1
	}
	return pc24.HighlightPulse(seconds)
}
