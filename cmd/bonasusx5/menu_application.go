//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
	"bonasusx5/internal/window"
)

var applicationSourceFileSystem = nap.NewCurrentSourceFileSystem(assets.ProbeAmbientFilePresenceASCII, assets.OpenAmbientSourceFileASCII)

type applicationCall func(*script.Runtime, gamecore.Provider, *gametext.Catalog) error
type menuCall struct {
	run    applicationCall
	result chan error
}

type menuApplication struct {
	creditsMedia session.CreditsMedia
	water        worldWaterCatalog

	closeWorldRenderer     func()
	detachPlotPublications func()
	detachGeometry         func() error
	geometry               nap.GeometryResidencyBackend
	detachTextureRelease   func()
	detachPrivateImages    func()
	graphicsWaited         bool
	catalog                *assets.Catalog
	crtInput               *session.CRTProcessInput
	link                   *worldLink
	calls                  chan menuCall
	stop                   chan struct{}
	done                   chan struct{}
	observe                bool
	err                    error
}

func playLink(interactive bool) *worldLink {
	b := newWorldLink()
	if interactive {
		b.overlay = &worldOverlay{}
		b.overlay.beginCycle()
	}
	return b
}
func configurePlay(r *script.Runtime, b *worldLink) error {
	r.ContinueAfterScriptErrors()
	if e := r.BindFFontRendererSource(b); e != nil {
		return e
	}
	if e := r.BindTextMeasure(b.textMeasurer(r)); e != nil {
		return e
	}
	if e := r.SetViewport(&b.view); e != nil {
		return e
	}
	engine, e := r.EngineSettings()
	if e != nil {
		return e
	}
	b.engine.Store(engine)
	if b.overlay != nil {
		if e := r.BindResolutionExchange(b.extent); e != nil {
			return e
		}
		return r.BindTabs(&b.overlay.controls)
	}
	return r.BindTabs(&gfc.Owner{})
}

func startMenuApplication(w *window.Window, core string, c *assets.Catalog, crtInput *session.CRTProcessInput, saved *userprofile.Profile, language int32, server string, observeUnitSound bool, diagnostics *playDiagnostics) (*menuApplication, error) {
	return startPlayerApplication(w, core, c, crtInput, saved, language, server, observeUnitSound, diagnostics, nil)
}

func startPlayerApplication(w *window.Window, core string, c *assets.Catalog, crtInput *session.CRTProcessInput, saved *userprofile.Profile, language int32, server string, observeUnitSound bool, diagnostics *playDiagnostics, direct *directWorld) (*menuApplication, error) {
	var link *worldLink
	if direct != nil {
		link = direct.link
	} else {
		link = playLink(true)
	}
	a := &menuApplication{catalog: c, crtInput: crtInput, link: link, calls: make(chan menuCall), stop: make(chan struct{}), done: make(chan struct{})}
	a.link.diagnostics = diagnostics
	a.link.view.Publish(presentation.ViewState{MainMenu: direct == nil})

	observed, err := a.prepareGraphics(w)
	if err != nil {
		return nil, err
	}
	display, err := w.Display()
	if err != nil {
		return nil, err
	}
	go func() {
		defer close(a.done)
		defer playwatch.Simulation.Enter(playwatch.Bootstrap).Leave()
		defer func() {

			a.detachWorld()
			if a.detachGeometry != nil {
				err := a.detachGeometry()
				a.err = errors.Join(a.err, err)
				if err == nil {
					a.detachGeometry = nil
				}
			}
		}()
		conf := session.Profile{PresentationDiagnostics: diagnostics.borrowedJournal(), Graphics: true, SourceFileSystem: applicationSourceFileSystem, CRTProcess: crtInput, PreMenu: true, Language: language, AudioServer: server, ObserveUnitSound: observeUnitSound, Input: &a.link.input}
		conf.VerifiedSave = direct != nil && direct.verified
		conf.StartupProfile, conf.Window = saved, display.ViewportMode()
		if configurePlayPort != nil {
			if err := configurePlayPort(c, &conf); err != nil {
				a.err = err
				return
			}
		}
		conf.BindGraphics = func(p gamecore.Provider) error {
			if a.detachGeometry != nil {
				return errors.New("application SDK geometry is already bound")
			}
			detach, err := session.BindApplicationGeometryResidency(p, a.link, observed)
			if err != nil {
				return err
			}
			a.detachGeometry = detach
			return nil
		}
		_, a.err = script.WithApplication(core, c, conf, func(r *script.Runtime) error { return configurePlay(r, a.link) }, func(r *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
			playwatch.Simulation.Mark(playwatch.Idle)
			if e := session.SetApplicationMenu(p, direct == nil); e != nil {
				return e
			}
			for {
				select {
				case <-a.stop:
					return nil
				case call := <-a.calls:
					e := call.run(r, p, t)
					if host := session.Check(p); host != nil {
						call.result <- errors.Join(e, host)
						return host
					}
					call.result <- e
				}
			}
		})
	}()

	if err := a.bindGraphics(w); err != nil {
		closeErr := a.close(w)
		if closeErr != nil && !errors.Is(err, closeErr) {
			err = errors.Join(err, closeErr)
		}
		return nil, err
	}
	return a, nil
}

func (a *menuApplication) detachWorld() {
	if a.detachPlotPublications != nil {
		a.detachPlotPublications()
		a.detachPlotPublications = nil
	}
	if a.closeWorldRenderer != nil {
		a.closeWorldRenderer()
		a.closeWorldRenderer = nil
	}
}
func (a *menuApplication) call(run applicationCall) error {
	req := menuCall{run: run, result: make(chan error, 1)}
	select {
	case a.calls <- req:
		return <-req.result
	case <-a.done:
		if a.err != nil {
			return a.err
		}
		return errors.New("menu application closed")
	}
}
func (a *menuApplication) playMenuSound(name string) error {
	return a.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
		return session.PlayScreenSound(p, name)
	})
}

func (a *menuApplication) close(w *window.Window) (closeErr error) {
	if a == nil {
		return nil
	}
	defer func() {
		if a.detachPrivateImages != nil {
			a.detachPrivateImages()
			a.detachPrivateImages = nil
		}
		if a.detachTextureRelease != nil {
			a.detachTextureRelease()
			a.detachTextureRelease = nil
		}
		a.geometry = nil

		if err := a.water.close(); err != nil {
			closeErr = errors.Join(closeErr, err)
		}
	}()
	select {
	case <-a.stop:
	default:
		close(a.stop)
	}
	for {
		select {
		case <-a.done:
			return a.err
		case q := <-a.link.textWidths:
			q.answer(w)
		case request := <-a.link.geometry:
			a.link.answerGeometryDuringStop(request, a.geometry)
		case request := <-a.link.plotRetirements:
			a.link.answerPlotRetirement(request)
		}
	}
}
func playApplication(a *menuApplication, b *worldLink, core string, c *assets.Catalog, conf session.Profile, loadingFromMain bool, run applicationCall) error {
	if a != nil {
		return a.call(func(r *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
			if e := session.EnterPostMenu(p, loadingFromMain); e != nil {
				return e
			}
			if e := session.SetApplicationMenu(p, false); e != nil {
				return e
			}
			a.link.view.Publish(presentation.ViewState{})
			if err := run(r, p, t); err != nil {
				return err
			}
			if b.transition().staysMounted() {

				if err := session.ReturnToMenu(p); err != nil {
					return fmt.Errorf("retire current world: %w", err)
				}
				a.detachWorld()
			}
			return nil
		})
	}
	_, e := script.WithApplication(core, c, conf, func(r *script.Runtime) error { return configurePlay(r, b) }, run)
	return e
}

func playReplayDirectory(explicit, personal string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if personal != "" {
		return filepath.Join(personal, "Replays"), nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "BonasusX5", "Replays"), nil
}

type menuScreen func(*script.Runtime, gamecore.Provider, func() error) error

func (a *menuApplication) intro(w *window.Window, profile string) error {
	return a.show(w, profile, "", true, func(r *script.Runtime, p gamecore.Provider, interact func() error) error {
		if err := r.ShowIntroMovie(); err != nil {
			return err
		}
		return interact()
	})
}
func (a *menuApplication) hall(w *window.Window, directory, profile string) error {
	return a.show(w, profile, "", false, func(r *script.Runtime, p gamecore.Provider, interact func() error) error {
		return session.WithReplayArchive(p, directory, nil, func() error {
			if e := r.ShowHallOfFame(); e != nil {
				return e
			}
			return interact()
		})
	})
}

func (a *menuApplication) showScript(w *window.Window, profile, server string, open func(*script.Runtime) error) error {
	return a.show(w, profile, server, false, func(r *script.Runtime, p gamecore.Provider, interact func() error) error {
		if e := open(r); e != nil {
			return e
		}
		return interact()
	})
}

func (a *menuApplication) show(w *window.Window, profile, server string, startup bool, screen menuScreen) (err error) {
	phase := playwatch.Menu
	if startup {
		phase = playwatch.Intro
	}
	defer playwatch.Screen.Enter(phase).Leave()
	display, e := w.Display()
	if e != nil {
		return e
	}
	source, e := colonizationRoot(a.catalog.InstallationDirectory(), os.Getenv("X5_COLONIZATION_ROOT"))
	if e != nil {
		fmt.Fprintln(os.Stderr, "Colonization water option unavailable:", e)
	}
	renderer, e := w.RendererIdentity()
	if e != nil {
		return e
	}
	waterAvailable := source != "" && renderer.Backend == window.RendererForwardPlus
	o := a.link.overlay
	if e = w.Listen(o.inbox); e != nil {
		return e
	}
	defer func() { err = errors.Join(err, w.Listen(nil)) }()
	var rendered *gfc.Frame
	var studio window.StudioIntro
	keys, e := w.ListenGround(func(v window.GroundEvent) {
		if studio.Input(v) {
			return
		}
		if v.Key != "" && rendered != nil && !rendered.BlocksScreenKeys() {
			o.inbox.Post(gfc.Input{Frame: rendered, Key: &gfc.ScreenKey{Token: v.Key, Down: v.Pressed, Alt: v.Alt, Shift: v.Shift, Ctrl: v.Ctrl}})
		}
	})
	if e != nil {
		return e
	}
	defer func() { err = errors.Join(err, keys.Close()) }()
	defer w.SetMovieAudio(nil)
	hideCursor := startup
	if startup {
		defer func() { err = errors.Join(err, w.SetCursorHidden(false)) }()
	}
	ctx, cancel := context.WithCancel(context.Background())
	type menuPresentation struct {
		path   string
		intro  bool
		result chan error
	}
	presentations := make(chan menuPresentation)
	present := func(req menuPresentation) error {
		req.result = make(chan error, 1)
		select {
		case presentations <- req:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case err := <-req.result:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	result := make(chan error, 1)
	go func() {
		result <- a.call(func(r *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
			recordDisplay(renderer, a.catalog.ModName(), p)
			if e := session.SetApplicationMenu(p, true); e != nil {
				return e
			}
			if e := bindDisplayProfile(ctx, r, p, profile, &display, server); e != nil {
				return e
			}
			if e := r.BindColonizationWater(func() bool { return waterAvailable }, nil); e != nil {
				return e
			}
			defer r.BindColonizationWater(nil, nil)
			if e := r.BindFramePacing(a.link.pacing.publish); e != nil {
				return e
			}
			defer r.BindFramePacing(nil)
			if e := r.BindMenuScenePresenter(func(path string) error {
				return present(menuPresentation{path: path})
			}); e != nil {
				return e
			}
			defer r.BindMenuScenePresenter(nil)
			endpoint, e := session.SoundOutput(p)
			if e != nil {
				return e
			}
			a.link.movieAudio.Store(endpoint)

			if startup && !r.NoIntroMovie() {
				disabled, err := r.NoMovies()
				if err != nil {
					return err
				}
				if !disabled {
					if err := present(menuPresentation{intro: true}); err != nil {
						return err
					}
				}
			}
			return screen(r, p, func() error {
				if e := o.syncForms(p); e != nil {
					return e
				}
				for o.controls.Snapshot().HasVisibleControls() {
					select {
					case <-ctx.Done():
						return nil
					case <-a.link.extent.Results.Ready():
						if e := r.AdvanceResolution(); e != nil {
							return e
						}
					case <-o.inbox.Ready():
						for _, event := range o.inbox.Take() {
							if taken, e := r.ResolutionInput(event); e != nil {
								return e
							} else if taken {
								if e := o.syncForms(p); e != nil {
									return e
								}
								continue
							}
							if event.IsForm() {
								if _, e := o.replyForm(p, event); e != nil {
									return e
								}
							} else if event.MovieCause != gfc.MovieEOF && slices.ContainsFunc(o.controls.Snapshot().SDKForms(), func(f gfc.PopupForm) bool { return !f.Minimized }) {

								continue
							} else {
								action, e := r.Dispatch(event)
								if e != nil && !errors.Is(e, gfc.ErrRetiredScreenInput) {
									return e
								}
								if a.observe && e == nil && action.Screen != nil && action.Screen.Link != nil {
									payload, err := json.Marshal(action.Screen)
									if err != nil {
										return err
									}
									fmt.Fprintf(os.Stderr, "Main menu link callback %s\n", payload)
								}
							}
							if e := o.syncForms(p); e != nil {
								return e
							}
						}
					case <-o.clock.Ready():
						if e := r.AdvanceResolution(); e != nil {
							return e
						}
						if e := r.UpdatePresentedScreens(o.clock.Take()); e != nil {
							return e
						}
					}
					if e := r.ManageHiddenScreens(); e != nil {
						return e
					}
					if e := o.syncForms(p); e != nil {
						return e
					}
				}
				return nil
			})
		})
	}()
	var tree *window.DialogTree
	defer func() {
		cancel()
		for result != nil {
			select {
			case q := <-a.link.textWidths:
				q.answer(w)
			case request := <-a.link.geometry:

				a.link.answerGeometryDuringStop(request, a.geometry)
			case e := <-result:
				err = errors.Join(err, e)
				result = nil
			}
		}
		err = errors.Join(err, tree.Close())
	}()
	tick := time.NewTicker(menuFramePeriod)
	defer tick.Stop()
	last := time.Now()
	extents := extentPresenter{exchange: a.link.extent}
	var previousIDs string
	var tabs tabObservation
	forms := popupObservation{menu: true}
	for {
		select {
		case e := <-result:
			result = nil
			return e
		case q := <-a.link.textWidths:
			q.answer(w)
		case request := <-a.link.geometry:

			request.answer(a.geometry)
		case req := <-presentations:
			if req.intro {
				if e = w.SetCursorHidden(true); e != nil {
					return e
				}
				hideCursor = false
				w.SetMovieAudio(a.link.movieAudio.Load())
				scope := playwatch.Screen.Enter(playwatch.Studio)
				req.result <- studio.Play(w)
				scope.Leave()

				last = time.Now()
				tick.Reset(menuFramePeriod)
				continue
			}

			scope := playwatch.Display.Enter(playwatch.MenuScene)
			sceneErr := w.OpenMenuScene(req.path)
			scope.Leave()
			if sceneErr != nil {
				w.CloseMenuScene()
			} else {
				fmt.Fprintf(os.Stderr, "Menu scene ready: %s\n", req.path)
			}
			req.result <- sceneErr
		case <-a.link.extent.Requests.Ready():
			extents.take(w)
		case now := <-tick.C:
			active, frameErr := privateSceneFrameActive(a.geometry)
			if frameErr != nil {
				return frameErr
			}
			if active {
				continue
			}
			if _, e = a.link.pacing.apply(w, nil); e != nil {
				return e
			}
			w.SetMovieAudio(a.link.movieAudio.Load())
			if e = w.SetEngineSettings(a.link.engine.Load()); e != nil {
				return e
			}
			frame := o.controls.Snapshot()
			if frame.PrivateTargetsRetired() {
				continue
			}
			if hideCursor && frame.HasVisibleControls() {
				if e = w.SetCursorHidden(true); e != nil {
					return e
				}
				hideCursor = false
			}
			changed := frame != rendered
			if changed {
				tree, e = w.Draw(frame, tree)
				if e != nil {
					return e
				}
				rendered = frame
			}
			closed, e := w.Step()
			if e != nil {
				return e
			}
			if closed {
				return window.ErrClosed
			}
			extents.afterStep(w, nil, nil)
			if changed && frame != nil {
				ids := frame.InputScreenIDs()
				key := fmt.Sprint(ids)
				if key != previousIDs {
					if len(ids) > 0 {
						fmt.Fprintf(os.Stderr, "Main menu screen ready %s\n", key)
					} else if dialogs := frame.IDs(); len(dialogs) > 0 {
						fmt.Fprintf(os.Stderr, "Main menu tab dialogs ready %v\n", dialogs)
					}
				}
				previousIDs = key
			}
			if a.observe {
				if e := tabs.observe(frame, tree); e != nil {
					return e
				}
				if e := forms.observe(tree); e != nil {
					return e
				}
			}
			o.clock.Advance(frame, now.Sub(last))
			last = now
		}
	}
}

type popupObservation struct {
	menu                bool
	measured, announced []window.FormBounds
}

func (o *popupObservation) changed(bounds []window.FormBounds) bool {
	same := func(a, b []window.FormBounds) bool {
		return slices.Equal(a, b) || reflect.DeepEqual(a, b)
	}

	if o.menu && !same(bounds, o.measured) {
		o.measured = bounds
		return false
	}
	if same(bounds, o.announced) {
		return false
	}
	o.announced = bounds
	return true
}

func (o *popupObservation) observe(tree *window.DialogTree) error {
	bounds, err := tree.FormBounds()
	if err != nil || !o.changed(bounds) {
		return err
	}
	if bounds == nil {
		bounds = []window.FormBounds{}
	}
	payload, err := json.Marshal(bounds)
	if err != nil {
		return err
	}
	if o.menu {
		fmt.Fprintf(os.Stderr, "Mapped menu popup controls %s\n", payload)
	} else {
		fmt.Fprintf(os.Stderr, "Mapped popup controls %s\n", payload)
	}
	return nil
}

type tabObservation struct {
	scene                         window.SceneObservation
	selected, announcedTabs       []int
	measured, announced           []window.TabControl
	measuredEdits, announcedEdits []window.StaticEditReport
	announcedDropDowns            []window.TabDropDownState
	announcedDropDownTabs         []int
	dropDownsObserved             bool
}

func (o *tabObservation) observe(frame *gfc.Frame, tree *window.DialogTree) error {
	if tree == nil {

		if len(o.announcedDropDowns) != 0 {
			if err := o.reportDropDowns(nil, nil); err != nil {
				return err
			}
		}
		*o = tabObservation{}
		return nil
	}
	current, err := o.scene.Observe(tree)
	if err != nil {
		return err
	}

	dropDowns, err := tree.TabDropDownStates()
	if err != nil {
		return err
	}
	if err := o.reportDropDowns(current.Selected, dropDowns); err != nil {
		return err
	}

	if !slices.Equal(current.StaticEdits, o.measuredEdits) {
		o.measuredEdits = current.StaticEdits
	} else if !slices.Equal(current.StaticEdits, o.announcedEdits) {
		payload, err := json.Marshal(current.StaticEdits)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Mapped menu static edits %s\n", payload)
		o.announcedEdits = current.StaticEdits
	}
	if len(frame.IDs()) == 0 {
		o.selected, o.announcedTabs, o.measured, o.announced = nil, nil, nil, nil
		return nil
	}
	rows, err := tree.TabControlBounds()
	if err != nil {
		return err
	}
	if !slices.Equal(rows, o.measured) || !slices.Equal(current.Selected, o.selected) {
		o.measured, o.selected = rows, current.Selected
		return nil
	}
	if slices.Equal(o.announced, rows) && slices.Equal(o.announcedTabs, o.selected) {
		return nil
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Mapped menu tab %v controls %s\n", o.selected, payload)
	o.announced, o.announcedTabs = rows, o.selected
	return nil
}

func (o *tabObservation) reportDropDowns(tabs []int, states []window.TabDropDownState) error {
	if o.dropDownsObserved && slices.Equal(states, o.announcedDropDowns) &&
		slices.Equal(tabs, o.announcedDropDownTabs) {
		return nil
	}
	if states == nil {
		states = []window.TabDropDownState{}
	}
	payload, err := json.Marshal(states)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stderr, "Mapped menu tab %v dropdowns %s\n", tabs, payload); err != nil {
		return err
	}
	o.announcedDropDowns = slices.Clone(states)
	o.announcedDropDownTabs = slices.Clone(tabs)
	o.dropDownsObserved = true
	return nil
}
