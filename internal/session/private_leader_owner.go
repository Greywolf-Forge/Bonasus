//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type PrivateLeaderheadSpec struct {
	Identity         presentation.PrivateSceneIdentity
	Leader, Attitude int32
	Width, Height    int32
	Background       bool
}

type PrivateLeaderhead struct {
	host                                              *services
	provider                                          gamecore.Provider
	assets                                            *nap.CurrentAssets
	renderer                                          presentation.PrivateSceneRenderer
	spec                                              PrivateLeaderheadSpec
	queries                                           *privateLeaderQueries
	tree                                              *nap.CurrentTree
	root                                              nap.CurrentAVSlot
	foreground, background                            *presentation.CurrentAnimationWrapper
	nested                                            *PrivateLeaderhead
	camera                                            nap.CurrentCameraReference
	target                                            presentation.PrivateSceneTarget
	targetConstruction                                *privateLeaderTargetConstruction
	postprocess                                       *presentation.PrivateScenePostprocess
	image                                             presentation.PrivateSceneImageMember
	callback                                          *privateLeaderCallback
	pendingBackgroundKFM, pendingForegroundKFM        *nap.CurrentKFMSource
	pendingBackgroundActor, pendingForegroundActor    *nap.CurrentActor
	pendingBackgroundBody, pendingForegroundOutput    *nap.CurrentAsset
	backgroundImport, foregroundImport                *nap.CurrentImport
	foregroundLocal                                   nap.CurrentAVSlot
	foregroundTool                                    nap.CurrentKFMReference
	initialPath, backgroundPath, foregroundPath       string
	initialPresent, replacementForeground             bool
	namedWalkStarted, namedWalkComplete, namedRetired bool
	unloadStage                                       uint8
	childRetirement                                   privateLeaderChildCacheRetirement
	player, otherPlayer, auxiliary                    int32
	leader, attitude                                  int32
	explicitAttitude, withBackground, flag21, family  bool
	width, height, requestedWidth, requestedHeight    int32
	metadata                                          privateLeaderMetadata
	vertexVersion, pixelVersion                       uint32
	elapsed                                           float32
	phase                                             string
	failure                                           error
	constructed, attached, detached, terminal         bool
}

type privateLeaderMetadata struct {
	first, second int32
	kind          int32
	wide, narrow  string
}

type privateLeaderheadProcess struct {
	leader int32
	time   float32
}

func NewPrivateLeaderhead(p gamecore.Provider, spec PrivateLeaderheadSpec, renderer presentation.PrivateSceneRenderer) (owner *PrivateLeaderhead, err error) {
	return newPrivateLeaderhead(p, spec, renderer, nil)
}

func newPrivateLeaderhead(p gamecore.Provider, spec PrivateLeaderheadSpec, renderer presentation.PrivateSceneRenderer, pair *gfc.NativePlayerLeader) (owner *PrivateLeaderhead, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if renderer == nil || h.privateScenes == nil || h.privateScenes.closed || h.graphicsAssets == nil || h.graphicsBinding == nil || !h.graphicsBinding.bound {
		return nil, errors.New("private leader requires the application's live graphics binding")
	}

	owner = &PrivateLeaderhead{
		host: h, provider: p, assets: h.graphicsAssets, renderer: renderer, spec: spec,
		player: -1, otherPlayer: -1, auxiliary: -1, leader: spec.Leader, attitude: spec.Attitude,
		explicitAttitude: true, withBackground: spec.Background, flag21: true, family: true,
		width: spec.Width, height: spec.Height, requestedWidth: spec.Width, requestedHeight: spec.Height,
		metadata: privateLeaderMetadata{first: -1, second: -1, kind: 0x23},
		phase:    "leader view: initialize state",
	}
	h.privateScenes.owners = append(h.privateScenes.owners, owner)
	defer func() {
		if err != nil {
			owner.failure = fmt.Errorf("PrivateLeaderhead %s: %w", owner.phase, err)
			h.privateScenes.failure = owner.failure
			err = owner.failure
		}
	}()
	if pair != nil {
		owner.phase = "leader view: resolve player leader"
		owner.player, owner.otherPlayer = pair.Player, pair.OtherPlayer
		owner.explicitAttitude = false
		owner.withBackground = pair.Background
		owner.leader, err = owner.playerValue(false)
		if err != nil {
			return owner, err
		}
		owner.spec.Leader = owner.leader
		owner.spec.Background = pair.Background
	}
	if err = owner.load(); err != nil {
		return owner, err
	}
	owner.phase = "leader view: select initial action"
	if err = owner.action(0); err != nil {
		return owner, err
	}

	owner.phase = "leader view: read leader history"
	if owner.leader != h.privateLeaderProcess.leader {
		h.privateLeaderProcess.leader = owner.spec.Leader
		h.privateLeaderProcess.time = 0
	}
	owner.constructed = true
	owner.phase = "live"
	return owner, nil
}

func (s *PrivateLeaderhead) check() error {
	if s == nil || s.host == nil || s.assets == nil {
		return errors.New("private leader has no SDK owner")
	}
	h, err := preMenuOwner(s.provider)
	if err != nil {
		return err
	}
	if h != s.host || h.graphicsAssets != s.assets {
		return errors.New("private leader lost its application graphics owner")
	}
	return nil
}

func (s *PrivateLeaderhead) load() error {

	s.phase = "leader view: check shader capability"
	device, ok := s.renderer.(presentation.PrivateLeaderheadDevice)
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "leader view: shader capability query is unavailable"}
	}
	var err error
	s.vertexVersion, s.pixelVersion, err = device.PrivateLeaderheadShaderVersions()
	if err != nil {
		return err
	}

	s.phase = "leader view: read bloom setting"
	var bloom [12]byte
	if _, err = s.assets.UpdateShaderGlobal("g_f3BloomFactors", 12, bloom[:]); err != nil {
		return err
	}
	s.phase = "leader view: check hardware support"
	blocked, err := device.PrivateLeaderheadHardwareGuard()
	if err != nil {
		return err
	}
	if blocked {
		s.vertexVersion, s.pixelVersion = 0, 0
	}
	s.queries, err = s.host.privateLeaderQueries(s.provider, s.leader)
	if err != nil {
		return err
	}
	return s.loadArt()
}

func (s *PrivateLeaderhead) privateIdentity() presentation.PrivateSceneIdentity {
	return s.spec.Identity
}
func (s *PrivateLeaderhead) privateTerminal() bool      { return s.terminal }
func (s *PrivateLeaderhead) privateClockAttached() bool { return s.attached && !s.detached }

type PrivateLeaderheadState struct {
	Identity                                                           presentation.PrivateSceneIdentity
	Phase, Failure                                                     string
	Leader, Attitude, Player, OtherPlayer, Auxiliary                   int32
	Width, Height, RequestedWidth, RequestedHeight                     int32
	Background, ExplicitAttitude, Flag21, Family                       bool
	MetadataFirst, MetadataSecond, MetadataKind                        int32
	MetadataWide, MetadataNarrow                                       string
	Root, Foreground, BackgroundActor, Camera, Target, Callback, Image bool
	Constructed, Attached, Detached, Terminal                          bool
}

func (s *PrivateLeaderhead) State() (PrivateLeaderheadState, error) {
	if err := s.check(); err != nil {
		return PrivateLeaderheadState{}, err
	}
	state := PrivateLeaderheadState{
		Identity: s.spec.Identity, Phase: s.phase, Leader: s.leader, Attitude: s.attitude,
		Player: s.player, OtherPlayer: s.otherPlayer, Auxiliary: s.auxiliary,
		Width: s.width, Height: s.height, RequestedWidth: s.requestedWidth, RequestedHeight: s.requestedHeight,
		Background: s.withBackground, ExplicitAttitude: s.explicitAttitude, Flag21: s.flag21, Family: s.family,
		MetadataFirst: s.metadata.first, MetadataSecond: s.metadata.second, MetadataKind: s.metadata.kind,
		MetadataWide: s.metadata.wide, MetadataNarrow: s.metadata.narrow,
		Root: !s.root.Borrow().IsNull(), Foreground: s.foreground != nil, BackgroundActor: s.background != nil,
		Camera: !s.camera.IsNull(), Target: s.target != 0, Callback: s.callback != nil, Image: !s.image.Borrow().IsNull(),
		Constructed: s.constructed, Attached: s.attached, Detached: s.detached, Terminal: s.terminal,
	}
	if s.failure != nil {
		state.Failure = s.failure.Error()
	}
	return state, nil
}
