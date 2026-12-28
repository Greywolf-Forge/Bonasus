//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"weak"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/script"
	"bonasusx5/internal/window"
)

type textExtent struct {
	width int32
	err   error
}
type textWidthQuery struct {
	style    theme.Style
	banks    *gametext.CaptionBanks
	font     theme.FontFace
	text     string
	result   chan textExtent
	renderer *ffontRendererQuery
}

func (q textWidthQuery) answer(w *window.Window) {
	if q.renderer != nil {
		q.renderer.answer(w)
		return
	}
	if _, err := w.UseGameCaptionFont(q.font, q.banks); err != nil {
		q.result <- textExtent{err: err}
		return
	}
	width, err := w.MeasureGameCaption(q.style, q.text)
	q.result <- textExtent{width, err}
}

func (b *worldLink) textMeasurer(r *script.Runtime) func(string) (int32, error) {

	var style *theme.Style
	var cache captionWidthCache
	reply := make(chan textExtent, 1)
	return func(text string) (int32, error) {
		face, banks := b.font.Load(), b.gameFonts.Load()
		if face == nil {
			return 0, errors.New("determineWidth requires the active display font")
		}
		if width, ok := cache.lookup(face, banks, text); ok {
			return width, nil
		}
		if style == nil {
			registry, err := r.ScreenTheme()
			if err != nil {
				return 0, err
			}
			style, err = registry.Lookup(gfc.DefaultControlStyleProperty)
			if err != nil {
				return 0, err
			}
			if style == nil {
				return 0, errors.New("missing GFC default control style")
			}
		}
		b.textWidths <- textWidthQuery{style: *style, font: *face, banks: banks, text: text, result: reply}
		v := <-reply
		if v.err == nil {
			cache.remember(text, v.width)
		}
		return v.width, v.err
	}
}

type ffontRendererOperation uint8

const (
	ffontCurrentRenderer ffontRendererOperation = iota + 1
	ffontOnscreenColorBuffer
)

type ffontRendererReply struct {
	identity weak.Pointer[window.Window]
	err      error
}

type ffontRendererQuery struct {
	operation ffontRendererOperation
	identity  weak.Pointer[window.Window]
	read      func(nap.Current2DBufferReference) error
	result    chan ffontRendererReply
}

func (q *ffontRendererQuery) answer(w *window.Window) {
	var reply ffontRendererReply
	var zero weak.Pointer[window.Window]
	switch q.operation {
	case ffontCurrentRenderer:
		if q.identity != zero || q.read != nil {
			reply.err = errors.New("FFont renderer probe carries an onscreen operation")
		} else {

			reply.identity = weak.Make(w)
		}
	case ffontOnscreenColorBuffer:
		if q.read == nil {
			reply.err = errors.New("FFont onscreen callback is nil")
		} else if w == nil || q.identity == zero || q.identity != weak.Make(w) {
			reply.err = errors.New("FFont onscreen role lost its original Window binding")
		} else {
			buffer, err := w.BorrowCurrentOnscreenColorBuffer()
			reply.err = err
			if err == nil {

				reply.err = q.read(buffer)
			}
		}
	default:
		reply.err = errors.New("unknown FFont renderer operation")
	}
	q.result <- reply
}

func (b *worldLink) callFFontRenderer(q ffontRendererQuery) (ffontRendererReply, error) {
	if b == nil || b.textWidths == nil {
		return ffontRendererReply{}, errors.New("FFont renderer has no presentation bridge")
	}
	q.result = make(chan ffontRendererReply, 1)

	b.textWidths <- textWidthQuery{renderer: &q}
	reply := <-q.result
	return reply, reply.err
}

var _ gfc.FFontRendererSource = (*worldLink)(nil)

func (b *worldLink) CurrentFFontRenderer() (gfc.FFontOnscreenColorBufferSource, error) {
	reply, err := b.callFFontRenderer(ffontRendererQuery{operation: ffontCurrentRenderer})
	if err != nil {
		return nil, err
	}
	if reply.identity == (weak.Pointer[window.Window]{}) {
		return nil, nil
	}
	return ffontRendererRole{bridge: b, identity: reply.identity}, nil
}

type ffontRendererRole struct {
	bridge   *worldLink
	identity weak.Pointer[window.Window]
}

var _ gfc.FFontOnscreenColorBufferSource = ffontRendererRole{}

func (r ffontRendererRole) WithCurrentOnscreenColorBuffer(read func(nap.Current2DBufferReference) error) error {
	if read == nil {
		return errors.New("FFont onscreen callback is nil")
	}
	_, err := r.bridge.callFFontRenderer(ffontRendererQuery{
		operation: ffontOnscreenColorBuffer, identity: r.identity, read: read,
	})
	return err
}
