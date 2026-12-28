package app

import "time"

type FreshClock struct {
	Last        uint32
	Updates     uint64
	MinInterval uint32
}

func ReporterDelta(now, completed, game uint32) float32 {
	if completed == 0 {
		completed = game
	}
	return min(float32(now-completed)*float32(.001), float32(.25))
}

func (c FreshClock) Wait(now uint32) time.Duration {
	elapsed := now - c.Last
	if elapsed > 250 {
		return 0
	}
	return time.Duration(251-elapsed) * time.Millisecond
}

func (c *FreshClock) Stamp(now uint32) {
	if c.Updates > 0 {
		elapsed := now - c.Last
		if c.Updates == 1 || elapsed < c.MinInterval {
			c.MinInterval = elapsed
		}
	}
	c.Updates++
	c.Last = now
}
