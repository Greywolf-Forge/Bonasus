//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/async"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/session"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
	"errors"
	"image"
	"time"
)

type minimapDraw struct {
	source  *terrain.Surface
	targets []*minimap.BaseRequest
	replay  chan *image.NRGBA
}

func (b *worldLink) requestMinimap(p gamecore.Provider) error {
	dirty, err := session.TakeFullMinimapDirty(p)
	if err != nil {
		return err
	}
	if !dirty {
		return session.RefreshBuilderMinimap(p)
	}
	targets := b.overlay.controls.FullMinimapTargets()
	if len(targets) == 0 {
		return nil
	}
	source, err := session.CaptureMinimapTerrain(p)
	if err != nil {
		return err
	}
	b.minimaps.Post(minimapDraw{source: source, targets: targets})
	return nil
}

func (b *worldLink) requestMinimapChange(p gamecore.Provider, s *minimap.Surface) error {
	source, err := session.CaptureMinimapTerrain(p)
	if err != nil {
		return err
	}
	if !s.HasBaseRequest() {
		b.minimaps.Post(minimapDraw{source: source, targets: []*minimap.BaseRequest{s.RequestBase()}})
	}
	crop, err := s.RequestChanged()
	if err != nil {
		return err
	}
	if crop != nil {
		b.minimaps.Post(minimapDraw{source: source, targets: []*minimap.BaseRequest{crop}})
	}
	return nil
}

type mapRenderer struct {
	pending *window.MinimapCapture
	current minimapDraw
	queued  []minimapDraw
}

func (r *mapRenderer) hasReplay() bool {
	if r.current.replay != nil {
		return true
	}
	for _, request := range r.queued {
		if request.replay != nil {
			return true
		}
	}
	return false
}

func (r *mapRenderer) idle() bool {
	return len(r.current.targets) == 0 && len(r.queued) == 0
}

func (r *mapRenderer) close() error {
	e := r.pending.Close()
	r.pending = nil
	r.current = minimapDraw{}
	r.queued = nil
	return e
}

func (r *mapRenderer) step(w *window.Window, q *async.Inbox[minimapDraw], sample *frameSample) error {
	for _, job := range q.Take() {
		type cameraKey struct {
			size    image.Point
			region  minimap.Region
			partial bool
		}
		groups := make(map[cameraKey]int)
		for _, dst := range job.targets {
			region, partial := dst.Region()
			key := cameraKey{dst.Size(), region, partial}
			if i, ok := groups[key]; ok {
				r.queued[i].targets = append(r.queued[i].targets, dst)
				continue
			}
			groups[key] = len(r.queued)
			r.queued = append(r.queued, minimapDraw{source: job.source, targets: []*minimap.BaseRequest{dst}, replay: job.replay})
		}
	}
	var mark time.Time
	if sample != nil {
		mark = time.Now()
	}
	if len(r.current.targets) > 0 {
		var onRead func()
		var readAt time.Time
		if sample != nil {
			onRead = func() { readAt = time.Now() }
		}
		ready, img, e := r.pending.Publish(r.current.targets, r.current.replay != nil, onRead)
		if sample != nil {
			if readAt.IsZero() {
				readAt = time.Now()
			}
			sample.MinimapReadNS = readAt.Sub(mark).Nanoseconds()
			mark = readAt
		}
		if e != nil || !ready {
			return e
		}
		if r.current.replay != nil {
			r.current.replay <- img
		}
		if sample != nil {
			sample.MinimapPublishNS = time.Since(mark).Nanoseconds()
			mark = time.Now()
		}

		r.current = minimapDraw{}
	}
	if len(r.queued) > 0 {
		r.current = r.queued[0]
		r.queued[0] = minimapDraw{}
		r.queued = r.queued[1:]
		var e error
		target := r.current.targets[0]
		if sample != nil {
			mark = time.Now()
			size := target.Size()
			sample.MinimapDraw = "base"
			if region, partial := target.Region(); partial {
				size = region.Raster.Size()
				sample.MinimapDraw = "crop"
			}
			sample.MinimapWidth, sample.MinimapHeight = size.X, size.Y
		}
		var crop *minimap.Region
		if region, partial := target.Region(); partial {
			crop = &region
		}
		previous := r.pending
		r.pending, e = w.DrawMinimap(r.current.source, target.Size(), crop, previous)
		if sample != nil {
			sample.MinimapDrawNS = time.Since(mark).Nanoseconds()
			mark = time.Now()
		}
		e = errors.Join(e, previous.Close())
		if sample != nil {
			sample.MinimapCloseNS = time.Since(mark).Nanoseconds()
		}
		return e
	}
	return nil
}
