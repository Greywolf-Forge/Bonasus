//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

func (b *worldLink) worldTickSources(timer <-chan time.Time, firstTimer, firstScreen bool) (<-chan time.Time, <-chan struct{}) {
	if b.overlay == nil || (b.loadingFirstUpdate && !firstTimer) {
		return timer, nil
	}

	if b.loadingFirstUpdate && !firstScreen {
		timer = nil
	}
	return timer, b.overlay.clock.Ready()
}

func (b *worldLink) loadingNeedsPoll(mode worldDrawMode, pending *pendingSceneFrame) bool {
	if b.rendererDrawingStopped {
		return false
	}
	if mode != drawWorld || pending != nil {
		return true
	}
	p := b.sourceTexturePending.Load()
	return p != nil && p.world.Load() == nil
}

type loadingArtRequest struct {
	finish       bool
	slides       *window.LoadingShow
	path         string
	world        *worldObservation
	release      bool
	interactive  bool
	continuation bool
	reply        chan loadingArtReply
}

type loadingArtReply struct {
	world *worldObservation
	err   error
	stale bool
}

func (r *loadingArtRequest) observeWorld(world *worldObservation, target *uint64) error {
	if world == nil {
		return errors.New("Loading draw lacks a complete world")
	}
	if r.world == world {
		return nil
	}
	if !r.continuation {
		return errors.New("initial world publication changed before its draw")
	}
	r.world, *target = world, 0
	return nil
}

func (b *worldLink) loadingDrawComplete(world, observed *worldObservation, target, completed uint64) bool {
	return world != nil && world == observed && world == b.latest.Load() &&
		target != 0 && completed >= target && b.sourceTexturePending.Load() == nil
}

type loadingQualification struct {
	request loadingArtRequest
	sent    bool
}

func (q *loadingQualification) prepare(world *worldObservation) {
	q.request = loadingArtRequest{world: world, continuation: true, reply: make(chan loadingArtReply, 1)}
	q.sent = false
}

func (b *worldLink) beginLoadingFirstUpdate(p gamecore.Provider) (*loadingQualification, error) {
	if err := b.captureLoadingWorld(p); err != nil {
		return nil, err
	}
	q := new(loadingQualification)
	q.prepare(b.latest.Load())
	return q, nil
}

func (b *worldLink) continueLoadingFirstUpdate(p gamecore.Provider, q *loadingQualification, reply loadingArtReply) (bool, error) {
	if reply.err != nil {
		return false, reply.err
	}
	if reply.world == nil {
		return false, errors.New("Loading continuation reply lacks its completed world")
	}
	if reply.stale {
		if !q.request.release || !q.request.continuation {
			return false, errors.New("stale reply outside the final Loading release")
		}

		if err := b.waitLoadingAssets(b.latest.Load()); err != nil {
			return false, err
		}
		q.prepare(b.latest.Load())
		return false, nil
	}
	if q.request.release {
		if reply.world != q.request.world {
			return false, errors.New("Loading release reply changed its qualified world")
		}

		b.loadingFirstUpdate = false
		b.loadingWorld = false
		return true, nil
	}
	complete, err := b.pollLoadingWorld(p, reply.world)
	if err != nil {
		return false, err
	}
	if !complete {
		if err := b.waitLoadingAssets(b.latest.Load()); err != nil {
			return false, err
		}
		q.prepare(b.latest.Load())
		return false, nil
	}
	if b.overlay != nil {
		if err := b.requestMinimap(p); err != nil {
			return false, err
		}
	}
	q.request = loadingArtRequest{world: reply.world, release: true, interactive: true, continuation: true, reply: make(chan loadingArtReply, 1)}
	q.sent = false
	return false, nil
}

func (b *worldLink) setLoadingArt(p gamecore.Provider, path string) error {
	return b.openLoadingArt(p, path, nil)
}

func (b *worldLink) openLoadingArt(p gamecore.Provider, path string, slides *window.LoadingShow) error {
	if path != "" {
		b.loadingWorld = true
	}
	r := loadingArtRequest{path: path, slides: slides, reply: make(chan loadingArtReply, 1)}
	return b.loadingRequest(p, r)
}

func (b *worldLink) releaseLoadingWorld(p gamecore.Provider) error {
	return b.releaseInitialLoading(b.plotCallbackReceivers(p), func() error {
		if err := b.waitLoadingAssets(b.latest.Load()); err != nil {
			return err
		}
		return b.qualifyLoadingWorld(p)
	})
}

func (b *worldLink) releaseInitialLoading(receive plotCallbackReceivers, qualify func() error) error {
	for {
		if b.overlay != nil {

			b.loadingScreenAfter = b.overlay.clock.Sequence()
		}
		request := loadingArtRequest{release: true, reply: make(chan loadingArtReply, 1)}
		if b.commandReceiver != nil {
			request.continuation, request.world = true, b.latest.Load()
		}
		reply, err := b.waitLoadingReply(request, receive)
		if err != nil || !reply.stale {
			return err
		}
		if qualify == nil {
			return errors.New("stale initial Loading release lacks its draw qualification")
		}
		if err := qualify(); err != nil {
			return err
		}
	}
}

func (b *worldLink) loadingRequest(p gamecore.Provider, r loadingArtRequest) error {
	return b.waitLoadingRequest(r, b.plotCallbackReceivers(p))
}

func (b *worldLink) waitLoadingRequest(r loadingArtRequest, receive plotCallbackReceivers) error {
	_, err := b.waitLoadingReply(r, receive)
	return err
}

var errLoadingApplicationDone = errors.New("application ended during Loading")

func (b *worldLink) waitLoadingReply(r loadingArtRequest, receive plotCallbackReceivers) (loadingArtReply, error) {
	receiver := b.commandReceiver
	sent := false
	initialRelease := r.release && !r.interactive
	var releaseReply *loadingArtReply
	acceptReply := func(out loadingArtReply) error {
		if out.err != nil {
			return out.err
		}
		if initialRelease {
			if out.world == nil || (out.stale && !r.continuation) {
				return errors.New("initial Loading release lacks its completed world")
			}
			if out.stale {
				return nil
			}

			b.loadingFirstUpdate = true
		}
		return nil
	}
	var commands <-chan struct{}
	handlePlotCallback := func(request plotCallbackRequest) { request.answer(receive) }
	if receiver != nil {
		if !b.unitFrameReceiverLive.Load() {
			return loadingArtReply{}, errors.New("Loading lost its installed WORLD command receiver")
		}
		commands = b.commands.Ready()
		handlePlotCallback = receiver.handlePlotCallback
		if initialRelease {
			if receiver.acceptLoadingRelease != nil {
				return loadingArtReply{}, errors.New("nested initial Loading release wait")
			}
			receiver.acceptLoadingRelease = func() error {
				if !sent {
					return errors.New("first Loading frame preceded its release request")
				}
				if releaseReply != nil {
					return acceptReply(*releaseReply)
				}
				select {
				case out := <-r.reply:
					releaseReply = &out
					return acceptReply(out)
				default:

					return errors.New("first Loading frame preceded its release acknowledgement")
				}
			}
			defer func() { receiver.acceptLoadingRelease = nil }()
		}
	}
	applyCommands := func() error {
		if err := receiver.apply(); err != nil {
			return err
		}
		if b.exitDesktop {
			return errLoadingApplicationDone
		}
		return nil
	}
	for !sent {
		select {
		case b.loadingArt <- r:
			sent = true
		case request := <-b.plotCallbacks:
			handlePlotCallback(request)
		case <-commands:
			if err := applyCommands(); err != nil {
				return loadingArtReply{}, err
			}
			if releaseReply != nil {
				return *releaseReply, releaseReply.err
			}
		case <-b.stop:
			return loadingArtReply{}, window.ErrClosed
		}
	}
	for {
		select {
		case out := <-r.reply:
			return out, acceptReply(out)
		case request := <-b.plotCallbacks:
			handlePlotCallback(request)
		case <-commands:
			if err := applyCommands(); err != nil {
				return loadingArtReply{}, err
			}
			if releaseReply != nil {
				return *releaseReply, releaseReply.err
			}
		case <-b.stop:
			return loadingArtReply{}, window.ErrClosed
		}
	}
}

func (b *worldLink) waitLoadingAssets(world *worldObservation) error {

	for _, city := range world.cities {
		for _, model := range city.Effects.Models {
			if model.Asset != nil && model.Asset.Source() == nil {
				select {
				case <-model.Asset.Ready():
				case <-b.stop:
					return window.ErrClosed
				}
			}
		}
	}
	return nil
}

func (b *worldLink) captureLoadingWorld(p gamecore.Provider) error {
	_, err := b.captureLoadingWorldState(p)
	return err
}

func (b *worldLink) captureLoadingWorldState(p gamecore.Provider) (session.TurnSlice, error) {
	state, err := session.ReadTurnSlice(p)
	if err != nil {
		return state, err
	}
	if err := b.capture(p, state, nil); err != nil {
		return state, err
	}
	if receiver := b.commandReceiver; receiver != nil {
		receiver.state = state
	}
	return state, b.waitLoadingAssets(b.latest.Load())
}

func (b *worldLink) pollLoadingWorld(p gamecore.Provider, drawn *worldObservation) (bool, error) {
	changed, err := session.ApplyPlotRegions(p, b.plotRegions.Take())
	if err != nil {
		return false, err
	}
	cities, err := session.PollCityLayouts(p, drawn.turn, b.cityLayouts.Take())
	if err != nil {
		return false, err
	}
	if changed || cities {
		if err := b.captureLoadingWorld(p); err != nil {
			return false, err
		}
		return false, nil
	}
	if drawn != b.latest.Load() {
		return false, nil
	}
	if len(drawn.surface.PlotRegionRequests()) != 0 {
		return false, errors.New("initial world draw left unanswered plot region requests")
	}
	return true, nil
}

func (b *worldLink) prepareLoadingWorld(p gamecore.Provider) error {
	b.loadingWorld = true
	if b.loadingSynchronous {
		return errors.New("nested synchronous Loading preparation")
	}
	b.loadingSynchronous = true
	defer func() { b.loadingSynchronous = false }()
	if err := b.initializePlotGraphics(p); err != nil {
		return err
	}
	state, err := b.captureLoadingWorldState(p)
	if err != nil {
		return err
	}
	if b.latest.Load().projectedWater() {
		if b.installInitialCommands == nil {
			return errors.New("projected initial WORLD lacks its bound command initializer")
		}
		if err := b.installInitialCommands(state); err != nil {
			return err
		}
	}
	return b.qualifyLoadingWorld(p)
}

func (b *worldLink) qualifyLoadingWorld(p gamecore.Provider) error {
	for {
		world := b.latest.Load()
		request := loadingArtRequest{world: world, continuation: b.commandReceiver != nil, reply: make(chan loadingArtReply, 1)}
		reply, err := b.waitLoadingReply(request, b.plotCallbackReceivers(p))
		if err != nil {
			return err
		}
		if reply.world == nil || reply.stale {
			return errors.New("initial Loading reply lacks its completed world")
		}
		complete, err := b.pollLoadingWorld(p, reply.world)
		if err != nil || complete {
			return err
		}
	}
}

func newLoadingShow(p gamecore.Provider, text *gametext.Catalog, registry *theme.Registry, rows []presentation.LoadingSlide, end, pop bool, stage *atomic.Uint32) (*window.LoadingShow, error) {
	face, err := registry.NormalFont()
	if err != nil {
		return nil, err
	}
	progress, err := registry.Lookup("GFC_Control_StandardProgress_Style")
	if err != nil {
		return nil, err
	}
	if progress == nil {
		return nil, fmt.Errorf("active theme lacks the standard Progress style")
	}
	windowStyle, err := registry.Lookup("Window_NoTitleBar_Style")
	if err != nil {
		return nil, err
	}
	if windowStyle == nil {
		return nil, fmt.Errorf("active theme lacks the embedded Loading window")
	}
	surface, err := windowStyle.NormalWindowSurface()
	if err != nil {
		return nil, err
	}
	if surface == nil {
		return nil, fmt.Errorf("unsupported Loading window surface %s", windowStyle.Name)
	}
	stage.Store(uint32(presentation.LoadInitializing))
	show := &window.LoadingShow{Slides: presentation.OrderedSlides{Rows: rows, Pop: pop}, End: end, Font: face, Progress: *progress, Surface: surface,
		Stage: func() presentation.LoadingPhase { return presentation.LoadingPhase(stage.Load()) }, Clock: session.GameMilliseconds}
	if err = show.BindHeading(registry); err != nil {
		return nil, err
	}
	show.Hints, err = session.LoadingHints(p, text)
	if err != nil {
		return nil, err
	}
	show.Captions[presentation.LoadOpen] = "Loading"
	for i, key := range []string{"TXT_KEY_INIT_INITIALIZING", "TXT_KEY_INIT_GRAPHICS", "TXT_KEY_INIT_SETUP_PLAYERS", "TXT_KEY_INIT_SETUP_MAP", "TXT_KEY_INIT_SETUP_INTERFACE", "TXT_KEY_INIT_ELAPSED_TIME"} {
		show.Captions[i+1], err = text.Plain(key)
		if err != nil {
			return nil, err
		}
	}
	if rows != nil {
		style, err := registry.Lookup(theme.ButtonFactoryStyle(0))
		if err != nil {
			return nil, err
		}
		if style == nil {
			return nil, fmt.Errorf("active theme lacks the standard Loading button")
		}
		show.Button = *style
		show.Play, err = text.Plain("TXT_KEY_STOP_SLIDESHOW")
		if err != nil {
			return nil, err
		}
	}
	return show, nil
}
