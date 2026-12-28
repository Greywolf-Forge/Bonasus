//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "pointer.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime/cgo"
	"time"
	"unsafe"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/bink"
	"bonasusx5/internal/gfc"
)

type decodedVideo struct {
	info             bink.Info
	sample           bink.Sample
	decoded, skipped int64
	err              error
}

type videoPlayer struct {
	source                                    string
	open                                      bink.Opener
	ctx                                       context.Context
	cancel                                    context.CancelFunc
	voice                                     *audio.MovieVoice
	events                                    chan decodedVideo
	start                                     chan movieClock
	refs                                      int
	surface                                   *C.x5_rgba_surface
	info                                      bink.Info
	pending                                   *bink.Sample
	epoch                                     time.Time
	frames                                    int64
	lastPTS                                   time.Duration
	lastFrame, pendingFrame, decoded, skipped int64
	openErr                                   error
	eof                                       bool
}

type videoControl struct {
	key                    movieKey
	player                 *videoPlayer
	image, backdrop        nodeRef
	cleared, pendingScreen nodeRef
	backdropArt            string
	frame                  *gfc.Frame
	index                  int
	rect                   gfc.Rect
	client                 Bounds
	bound                  bool
	area                   gfc.Rect
}

func (w *Window) startVideo(path string, open bink.Opener) *videoPlayer {
	ctx, cancel := context.WithCancel(context.Background())
	p := &videoPlayer{source: path, open: open, ctx: ctx, cancel: cancel, events: make(chan decodedVideo), start: make(chan movieClock, 1)}
	if open == nil {
		open = bink.FromCatalog(w.textures.catalog, path)
	}
	w.videoWorkers.Add(1)
	go func() {
		defer w.videoWorkers.Done()
		send := func(v decodedVideo) bool {
			select {
			case p.events <- v:
				return true
			case <-ctx.Done():
				return false
			}
		}
		decoder, err := open(ctx, bink.Selection{Streams: bink.Video})
		if err != nil {
			send(decodedVideo{err: err})
			return
		}
		defer decoder.Close()
		info := decoder.Info()
		if !send(decodedVideo{info: info}) {
			return
		}
		p.decodeFrames(ctx, decoder)
	}()
	return p
}

func (p *videoPlayer) release() {
	p.refs--
	if p.refs != 0 {
		return
	}
	p.cancel()
	if p.voice != nil {
		p.voice.Close()
	}
	if p.surface != nil {
		C.x5_rgba_end(p.surface)
		p.surface = nil
	}
}

func videoRectangle(authored gfc.Rect, client Bounds, width, height int) (gfc.Rect, error) {
	if client.Width <= 0 || client.Height <= 0 || width <= 0 || height <= 0 {
		return gfc.Rect{}, errors.New("invalid movie or client dimensions")
	}
	x, y := int64(authored.X), int64(authored.Y)
	w, h := int64(authored.Width), int64(authored.Height)
	if w <= 0 {
		w = int64(client.Width)
	}
	if h <= 0 {
		h = w * int64(height) / int64(width)
	}
	if w > math.MaxInt32 || h > math.MaxInt32 || h <= 0 {
		return gfc.Rect{}, errors.New("unrepresentable movie rectangle")
	}
	if x < 0 {
		x = (int64(client.Width) - w) / 2
	}
	if y < 0 {
		y = (int64(client.Height) - h) / 2
	}
	return gfc.Rect{X: int32(x), Y: int32(y), Width: int32(w), Height: int32(h)}, nil
}

func videoClientBounds(d Display) Bounds {
	vp := d.ViewportMode()
	return Bounds{Width: vp.Width, Height: vp.Height}
}

func (s *scene) videoControl(parent, screenRoot nodeRef, scr gfc.Screen, index int, v gfc.ScreenWidget) (nodeRef, error) {
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	ctrl := &videoControl{key: movieKey{scr.Handle(), scr.Activation(), v.Allocation()}, frame: s.tree.frame, index: index, rect: v.Rect}
	if prev := s.w.gui; prev != nil {
		for _, old := range prev.videos {
			if old.key == ctrl.key && old.player.source == v.Art {
				ctrl.client, ctrl.player = old.client, old.player
				break
			}
		}
	}
	if ctrl.player == nil {
		display, err := s.w.Display()
		if err != nil {
			return root, err
		}
		ctrl.client = videoClientBounds(display)
	}
	if v.MovieBackground != "" {
		black := s.add(root, "TextureRect")
		s.set(black, "set_mouse_filter", 2)
		s.set(black, "set_expand_mode", 1)
		s.set(black, "set_stretch_mode", 0)
		ctrl.backdrop, ctrl.backdropArt = black, v.MovieBackground
		s.set(black, "set_visible", false)
	}

	ctrl.cleared = s.add(root, "ColorRect")
	s.set(ctrl.cleared, "set_color", rgba{0, 0, 0, 1})
	s.set(ctrl.cleared, "set_mouse_filter", 2)
	s.set(ctrl.cleared, "set_visible", false)
	img := s.add(root, "TextureRect")
	s.set(img, "set_expand_mode", 1)
	s.set(img, "set_stretch_mode", 0)
	s.set(img, "set_visible", false)
	s.set(img, "set_mouse_filter", 2)
	if s.err != nil {
		return root, s.err
	}
	ctrl.image = img
	if ctrl.player == nil {
		ctrl.player = s.w.startVideo(v.Art, nil)
	}
	ctrl.player.refs++
	s.tree.videos = append(s.tree.videos, ctrl)
	if s.w.input != nil {
		inbox := s.w.input
		handle := cgo.NewHandle(func(event GroundEvent) {

			if event.Pressed || event.Button <= 0 || event.Button >= 4 && event.Button <= 7 ||
				event.X < 0 || event.Y < 0 || event.X >= float32(ctrl.area.Width) || event.Y >= float32(ctrl.area.Height) {
				return
			}
			inbox.Post(gfc.Input{Frame: ctrl.frame, Dialog: ctrl.key.screen, Control: ctrl.index, MovieCause: gfc.MovieOnUp})
		})
		s.tree.textSignals = append(s.tree.textSignals, handle)
		var failure C.x5_win_error
		if C.x5_control_pointer(s.w.native, unsafe.Pointer(img), C.uintptr_t(handle), nil, 0, &failure) == 0 {
			return root, errors.New(C.GoString(&failure.text[0]))
		}
	}
	if ctrl.player.info.Width > 0 {
		if err := ctrl.layout(s); err != nil {
			return root, err
		}
		if ctrl.player.surface != nil {
			if err := ctrl.bind(s.w); err != nil {
				return root, err
			}
		}
	} else if ctrl.player.openErr == nil && !scr.RootHidden {

		ctrl.pendingScreen = screenRoot
		s.set(screenRoot, "set_visible", false)
	}
	return root, s.err
}

func (c *videoControl) reveal(s *scene) {
	if c.pendingScreen != nil {
		s.set(c.pendingScreen, "set_visible", true)
		c.pendingScreen = nil
	}
}

func (c *videoControl) layout(s *scene) error {
	if c.frame == nil {

		return nil
	}
	p := c.player
	rect, err := videoRectangle(c.rect, c.client, p.info.Width, p.info.Height)
	if err != nil {
		return err
	}
	if c.backdrop != nil {
		if _, err := s.attachButtonArt(c.backdrop, c.backdropArt); err != nil {
			return err
		}
		s.place(c.backdrop, gfc.Rect{Width: int32(c.client.Width), Height: int32(c.client.Height)})
		s.set(c.backdrop, "set_visible", true)
	}
	s.place(c.cleared, rect)
	s.set(c.cleared, "set_visible", p.surface == nil)
	s.place(c.image, rect)
	s.set(c.image, "set_visible", true)
	s.set(c.image, "set_mouse_filter", 0)
	c.area = rect
	c.reveal(s)
	return s.err
}

func (c *videoControl) bind(w *Window) error {
	p := c.player
	var failure C.x5_win_error
	if C.x5_rgba_bind(w.native, unsafe.Pointer(c.image), p.surface, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	s := scene{w: w}
	if c.cleared != nil {
		s.set(c.cleared, "set_visible", false)
	}
	c.bound = true
	return s.err
}

func (c *videoControl) advance(w *Window, now time.Time) error {
	p := c.player
	if p.voice != nil {
		if err := p.voice.State().Err; err != nil {
			return fmt.Errorf("movie audio %q: %w", p.source, err)
		}
	}
	if p.eof || p.openErr != nil {
		return nil
	}
	if p.pending == nil {
		select {
		case v := <-p.events:
			if v.err != nil && p.info.Width == 0 {
				if c.frame == nil {
					return v.err
				}

				p.openErr = v.err
				fmt.Fprintf(os.Stderr, "Bink open %q: %v\n", p.source, v.err)
				s := scene{w: w}
				c.reveal(&s)
				return errors.Join(s.err, w.SetCursorHidden(false))
			}
			if errors.Is(v.err, io.EOF) {
				if p.frames == 0 {
					return fmt.Errorf("movie %q ended before a video frame", p.source)
				}
				if v.decoded != p.frames+v.skipped || p.info.Frames > 0 && v.decoded != p.info.Frames {
					return fmt.Errorf("movie %q decoded %d of %d frames, presented %d, skipped %d", p.source, v.decoded, p.info.Frames, p.frames, v.skipped)
				}
				p.decoded, p.skipped = v.decoded, v.skipped
				p.eof = true
				if c.frame == nil {
					return nil
				}
				fmt.Fprintf(os.Stderr, "Bink %q complete: decoded=%d presented=%d skipped=%d elapsed=%s\n", p.source, v.decoded, p.frames, v.skipped, now.Sub(p.epoch))
				if w.input != nil {
					w.input.Post(gfc.Input{Frame: c.frame, Dialog: c.key.screen, Control: c.index, MovieCause: gfc.MovieEOF})
				}
				return nil
			}
			if v.err != nil {
				return fmt.Errorf("movie %q: %w", p.source, v.err)
			}
			if v.info.Width > 0 {
				p.info = v.info
				if err := c.layout(&scene{w: w}); err != nil {
					return err
				}
				if len(p.info.AudioTracks) > 0 && w.movieAudio.Ready() {
					voice, err := w.movieAudio.PrepareMovieFrom(p.ctx, p.source, 0, p.open)
					if err != nil {
						return err
					}
					p.voice = voice
				}
				return nil
			}
			p.pending = &v.sample
			p.pendingFrame = v.decoded
		default:
			return nil
		}
	}
	if p.epoch.IsZero() && p.voice != nil && !p.voice.State().Ready {
		return nil
	}
	if !p.epoch.IsZero() && now.Before(p.epoch.Add(p.pending.PTS)) {
		return nil
	}
	sample := p.pending
	pixels := (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(sample.RGBA)))
	n := C.size_t(len(sample.RGBA))
	var f C.x5_win_error
	if p.surface == nil {
		p.surface = C.x5_rgba_begin(w.native, C.uint32_t(p.info.Width), C.uint32_t(p.info.Height), pixels, n, &f)
		if p.surface == nil {
			return errors.New(C.GoString(&f.text[0]))
		}
	} else if C.x5_rgba_update(w.native, p.surface, pixels, n, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if !c.bound {
		if err := c.bind(w); err != nil {
			return err
		}
	}
	if p.epoch.IsZero() {
		p.epoch = time.Now().Add(-sample.PTS)
		if p.voice != nil {
			p.voice.Start(p.epoch)
		}
		p.start <- movieClock{epoch: p.epoch, audio: p.voice != nil}
	}
	p.frames++
	p.lastFrame = p.pendingFrame
	p.lastPTS = sample.PTS
	p.pending = nil
	return nil
}

func (w *Window) advanceVideos(now time.Time) error {
	if w.gui != nil {
		for _, c := range w.gui.videos {
			if err := c.advance(w, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Window) SetMovieAudio(output *audio.Output) { w.movieAudio = output }
