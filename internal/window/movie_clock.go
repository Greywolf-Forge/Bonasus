//go:build libgodot && linux && amd64 && cgo

package window

import (
	"context"
	"fmt"
	"time"

	"bonasusx5/internal/bink"
)

type movieClock struct {
	epoch time.Time
	audio bool
}

func (c movieClock) expires(info bink.Info, pts time.Duration) time.Time {
	if !c.audio || info.FrameRateNum <= 0 || info.FrameRateDen <= 0 {
		return time.Time{}
	}
	lateMS := 2000 * int64(info.FrameRateDen) / int64(info.FrameRateNum)
	return c.epoch.Add((pts/time.Millisecond + time.Duration(lateMS) + 1) * time.Millisecond)
}

func (p *videoPlayer) decodeFrames(ctx context.Context, decoder bink.Cursor) {
	info := decoder.Info()
	var spare, submitted bink.Sample
	var count, skipped int64
	var last time.Duration
	var clock movieClock
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		sample, err := decoder.NextInto(ctx, spare)
		if err == nil && (sample.Stream != bink.Video || len(sample.RGBA) == 0 || count > 0 && sample.PTS < last) {
			err = fmt.Errorf("unexpected video sample at frame %d, PTS %s", count+1, sample.PTS)
		}
		if err != nil {
			select {
			case p.events <- decodedVideo{err: err, decoded: count, skipped: skipped}:
			case <-ctx.Done():
			}
			return
		}
		count++
		last = sample.PTS
		var expiry <-chan time.Time
		if end := clock.expires(info, sample.PTS); !end.IsZero() {
			delay := time.Until(end)
			if delay <= 0 {
				spare = sample
				skipped++
				continue
			}
			if timer == nil {
				timer = time.NewTimer(delay)
			} else {
				timer.Reset(delay)
			}
			expiry = timer.C
		}
		select {
		case <-ctx.Done():
			return
		case <-expiry:
			spare = sample
			skipped++
		case p.events <- decodedVideo{sample: sample, decoded: count}:
			if timer != nil {
				timer.Stop()
			}
			spare, submitted = submitted, sample
			if count == 1 {
				select {
				case clock = <-p.start:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}
