//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/window"
)

type extentPresenter struct {
	exchange  *presentation.ExtentExchange
	pending   *presentation.ExtentRequest
	requested time.Time
	reframed  bool
}

func (p *extentPresenter) take(w *window.Window) {
	for _, q := range p.exchange.Requests.Take() {
		if p.pending != nil {
			p.exchange.Results.Post(presentation.ExtentResult{Request: q, Err: errors.New("display change already pending")})
			continue
		}
		p.pending = &q
		p.requested = time.Now()
		p.reframed = false
		if err := w.RequestExtent(q.Width, q.Height); err != nil {
			p.finish(err)
		}
	}
}
func (p *extentPresenter) finish(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not apply client mode %dx%d serial=%d: %v\n", p.pending.Width, p.pending.Height, p.pending.Serial, err)
	}
	p.exchange.Results.Post(presentation.ExtentResult{Request: *p.pending, Err: err})
	p.pending = nil
}
func (p *extentPresenter) afterStep(w *window.Window, land *window.Land, layout func(int, int) error) {
	q := p.pending
	if q == nil {
		return
	}
	observed, err := w.ObserveExtent(land)
	if err != nil {
		p.finish(err)
		return
	}
	if observed.Matches(q.Width, q.Height, p.reframed && observed.HasWorldTexture) {
		if !p.reframed {
			if layout != nil {
				if err := layout(q.Width, q.Height); err != nil {
					p.finish(err)
					return
				}
			}
			p.reframed = true
			return
		}
		fmt.Fprintf(os.Stderr, "Applied client mode %dx%d serial=%d root=%d texture=%d window=%dx%d world=%v\n",
			q.Width, q.Height, q.Serial, observed.WindowID, observed.TextureID, observed.X11[0], observed.X11[1], observed.WorldTexture)
		p.finish(nil)
		return
	}

	if time.Since(p.requested) > 5*time.Second {
		p.finish(fmt.Errorf("window did not apply %dx%d: %+v", q.Width, q.Height, observed))
	}
}
