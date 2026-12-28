//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
)

type PrivateMovieSpec struct {
	Identity      presentation.PrivateSceneIdentity
	NIF           string
	Width, Height int32
}

type PrivateMovie struct {
	host                                              *services
	provider                                          gamecore.Provider
	assets                                            *nap.CurrentAssets
	renderer                                          presentation.PrivateSceneRenderer
	spec                                              PrivateMovieSpec
	tree                                              *nap.CurrentTree
	root                                              nap.CurrentAVSlot
	camera                                            nap.CurrentCameraReference
	acquired                                          *nap.CurrentAsset
	target                                            presentation.PrivateSceneTarget
	targetConstruction                                *privateMovieTargetConstruction
	postprocess                                       *presentation.PrivateScenePostprocess
	elapsed                                           float32
	phase                                             string
	failure                                           error
	constructed, attached, detached, terminal         bool
	wrapperStarted, wrapperComplete                   bool
	namedWalkStarted, namedWalkComplete, namedRetired bool
	terminalPhase                                     uint8
}

func NewPrivateMovie(p gamecore.Provider, spec PrivateMovieSpec, renderer presentation.PrivateSceneRenderer) (owner *PrivateMovie, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if renderer == nil || h.privateScenes == nil || h.privateScenes.closed || h.graphicsAssets == nil || h.graphicsBinding == nil || !h.graphicsBinding.bound {
		return nil, errors.New("ModelMovie requires the application's live graphics binding")
	}
	owner = &PrivateMovie{host: h, provider: p, assets: h.graphicsAssets, renderer: renderer, spec: spec, phase: "movie: initialize state"}
	h.privateScenes.owners = append(h.privateScenes.owners, owner)
	defer func() {
		if err != nil {
			owner.failure = fmt.Errorf("PrivateMovie %s: %w", owner.phase, err)
			h.privateScenes.failure = owner.failure
			err = owner.failure
		}
	}()
	if err = owner.load(); err != nil {
		return owner, err
	}
	owner.constructed = true
	owner.phase = "live"
	return owner, nil
}

func (s *PrivateMovie) load() error {
	s.phase = "movie: load movie"
	var err error
	s.acquired, err = s.assets.Acquire(s.spec.NIF, 0x24)
	if err != nil {
		return err
	}
	if s.acquired == nil {
		return errors.New("ModelMovie Acquire returned no output owner")
	}
	ref, err := s.acquired.RootReference()
	if err != nil {
		return err
	}
	if err = s.root.Set(ref); err != nil {
		return err
	}
	if err = s.acquired.ReleaseRoot(); err != nil {
		return err
	}
	s.acquired = nil

	s.tree, _, err = s.root.Borrow().Resolve()
	if err != nil {
		return err
	}
	root, err := s.sceneRoot()
	if err != nil {
		return err
	}
	s.phase = "movie: find camera"
	s.camera, err = s.tree.FindCurrentCameraReference(root)
	if err != nil {
		return err
	}

	s.phase = "movie: refresh properties"
	if err = s.tree.PrepareUnitProperties(root); err != nil {
		return err
	}
	s.phase = "movie: refresh effects"
	if err = s.tree.RefreshLightScopes(root); err != nil {
		return err
	}
	s.phase = "movie: initialize root"
	if err = s.tree.UpdateAndParents(root, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true}); err != nil {
		return err
	}
	s.phase = "movie: register named inputs"
	s.namedWalkStarted = true
	if err = s.host.privateNamedInputs().walkPhysical(s.root.Borrow(), s.root.Borrow()); err != nil {
		return err
	}
	s.namedWalkComplete = true
	return s.constructTarget()
}
func (s *PrivateMovie) check() error {
	if s == nil || s.host == nil || s.assets == nil {
		return errors.New("private Movie has no SDK owner")
	}
	h, err := preMenuOwner(s.provider)
	if err != nil {
		return err
	}
	if h != s.host || h.graphicsAssets != s.assets {
		return errors.New("private Movie lost its application graphics owner")
	}
	return nil
}
func (s *PrivateMovie) sceneRoot() (int, error) {
	tree, root, err := s.root.Borrow().Resolve()
	if err != nil {
		return -1, err
	}
	if tree != s.tree {
		return -1, errors.New("Movie root left its actual CURRENT namespace")
	}
	return root, nil
}
func (s *PrivateMovie) privateIdentity() presentation.PrivateSceneIdentity { return s.spec.Identity }
func (s *PrivateMovie) privateTerminal() bool                              { return s.terminal }
func (s *PrivateMovie) privateClockAttached() bool                         { return s.attached && !s.detached }

func (s *PrivateMovie) Image() (nap.CurrentTextureReference, error) {
	if err := s.check(); err != nil {
		return nap.CurrentTextureReference{}, err
	}
	if !s.constructed || s.terminal {
		return nap.CurrentTextureReference{}, errors.New("Movie image requires its completed live constructor")
	}
	return s.postprocess.Image()
}

type PrivateMovieState struct {
	Identity                                  presentation.PrivateSceneIdentity
	Phase, Failure                            string
	Width, Height                             int32
	Elapsed                                   float32
	Root, Camera, Target, Postprocess         bool
	Constructed, Attached, Detached, Terminal bool
	WrapperStarted, WrapperComplete           bool
}

func (s *PrivateMovie) State() (PrivateMovieState, error) {
	if err := s.check(); err != nil {
		return PrivateMovieState{}, err
	}
	state := PrivateMovieState{Identity: s.spec.Identity, Phase: s.phase, Width: s.spec.Width, Height: s.spec.Height, Elapsed: s.elapsed,
		Root: !s.root.Borrow().IsNull(), Camera: !s.camera.IsNull(), Target: s.target != 0, Postprocess: s.postprocess != nil,
		Constructed: s.constructed, Attached: s.attached, Detached: s.detached, Terminal: s.terminal,
		WrapperStarted: s.wrapperStarted, WrapperComplete: s.wrapperComplete}
	if s.failure != nil {
		state.Failure = s.failure.Error()
	}
	return state, nil
}

func (s *PrivateMovie) constructWrapper() error {
	if s.wrapperStarted {
		return errors.Join(&nap.UnsupportedCurrent{Operation: "Movie wrapper retains its unfinished physical constructor"}, s.failure)
	}
	s.wrapperStarted = true
	s.phase = "movie: initialize control"

	return &nap.UnsupportedCurrent{Operation: "Movie wrapper physical Control and same-image DISPLAY receiver is unbound"}
}
