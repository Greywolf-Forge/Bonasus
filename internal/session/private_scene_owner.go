//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/processinput"
)

type PrivateSceneSpec struct {
	Identity              presentation.PrivateSceneIdentity
	NIF, KFM, Environment string
	Action                uint16
	Show, CameraMode      int32
	Width, Height         int32
	Scale                 float32
	NoRotate              bool
	unitPortrait          *gfc.UnitPortraitInvocation
}

type PrivateScene struct {
	coastalOrder                                                 bool
	host                                                         *services
	provider                                                     gamecore.Provider
	assets                                                       *nap.CurrentAssets
	spec                                                         PrivateSceneSpec
	renderer                                                     presentation.PrivateSceneRenderer
	tree                                                         *nap.CurrentTree
	camera                                                       *nap.CurrentEmbeddedCamera
	target                                                       presentation.PrivateSceneTarget
	targetAlpha                                                  *presentation.PrivateSceneTargetAlpha
	targetImages                                                 *presentation.PrivateSceneTargetImages
	targetConstruction                                           *privateSceneTargetConstruction
	allocationWidth, allocationHeight                            int32
	art, root                                                    nap.CurrentAVSlot
	actor                                                        nap.CurrentActorSlot
	artOrigin                                                    *nap.CurrentImport
	rawActor                                                     *nap.CurrentActor
	kfm                                                          *nap.CurrentKFMSource
	body, artOutput, environmentOutput                           *nap.CurrentAsset
	kf                                                           *nap.CurrentKFSource
	palette                                                      *privateScenePaletteQueries
	appearance                                                   *privateSceneAppearance
	phase                                                        string
	failure                                                      error
	constructed, membersComplete, terminal, detached             bool
	terminalPhase                                                uint8
	elapsed, yaw, elevation, distance, targetX, targetY, targetZ float32
	delay, speed, rate, angle                                    float32
	descending, leftDown, redraw                                 bool
	middleDown, rightDown, hovered, touched                      bool
	lastX, lastY                                                 int32
	input                                                        *processinput.Owner
	unitAttached                                                 bool
	attachment                                                   *privateSceneAttachment
}

type privateSceneAppearance struct {
	primary, secondary, decal  nap.CurrentSourceTextureSlot
	primaryCall, secondaryCall *nap.CurrentUnitColorTextureCallFrame
	decalPrefix                nap.CurrentSourceTextureReference
	returned                   bool
	releasePhase               uint8
}

func NewPrivateScene(p gamecore.Provider, spec PrivateSceneSpec, renderer presentation.PrivateSceneRenderer) (owner *PrivateScene, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if renderer == nil || h.privateScenes == nil || h.privateScenes.closed || h.graphicsAssets == nil || h.graphicsBinding == nil || !h.graphicsBinding.bound {
		return nil, errors.New("private scene requires the application's live graphics binding")
	}
	if spec.NIF == "" || spec.Width <= 0 || spec.Height <= 0 || spec.Show < 0 || spec.Show > 4 || spec.CameraMode < 0 {
		return nil, errors.New("private scene has no reached Art/target/source mode")
	}
	spec.Width, spec.Height, err = privateSceneTargetDimensions(spec.Width, spec.Height)
	if err != nil {
		return nil, err
	}
	owner = &PrivateScene{host: h, provider: p, assets: h.graphicsAssets, spec: spec, renderer: renderer,
		distance: 100, delay: 6, descending: true}
	owner.coastalOrder = spec.Show == 4 && h.engineSettings.Int("PediaAmphibModelOrder", 0) != 0
	owner.input = h.processInput
	h.privateScenes.owners = append(h.privateScenes.owners, owner)
	defer func() {
		if err != nil && !owner.terminal {
			owner.failure = fmt.Errorf("PrivateScene %s: %w", owner.phase, err)
			h.privateScenes.failure = owner.failure
			err = owner.failure
		}
	}()
	process, err := owner.assets.SourceTexturePolicyOwner()
	if err != nil {
		return owner, err
	}
	owner.tree = process.NewCurrentTree(&h.inlineTime)
	owner.phase = "scene setup: create embedded camera"
	owner.camera, err = owner.tree.NewEmbeddedCamera()
	if err != nil {
		return owner, err
	}
	owner.cameraPreset()
	owner.phase = "scene setup: load art"
	owner.artOutput, err = owner.assets.AcquirePlayerModel(spec.NIF, 0x24, nil)
	if owner.artOutput == nil && spec.unitPortrait != nil && h.privateScenes.applicationWorld && nap.CurrentModelFileMissing(err) {

		if closeErr := owner.camera.Destroy(); closeErr != nil {
			return owner, errors.Join(err, closeErr)
		}
		if dropErr := h.privateScenes.remove(owner); dropErr != nil {
			return owner, errors.Join(err, dropErr)
		}
		owner.terminal = true
		return owner, err
	}
	if err != nil {
		return owner, err
	}
	if owner.artOutput == nil || owner.artOutput.Origin == nil {
		return owner, errors.New("private Art acquisition returned NULL")
	}
	owner.artOrigin, err = owner.tree.AdoptCurrent(owner.artOutput.Origin)
	if err != nil {
		return owner, err
	}
	ref, err := owner.artOutput.RootReference()
	if err != nil {
		return owner, err
	}
	if err = owner.art.Set(ref); err != nil {
		return owner, err
	}
	if err = owner.artOutput.ReleaseRoot(); err != nil {
		return owner, err
	}
	owner.artOutput = nil
	if spec.KFM != "" {
		if err = owner.constructActor(); err != nil {
			return owner, err
		}
	}
	owner.phase = "scene setup: position and scale art"
	art, err := owner.artRoot()
	if err != nil {
		return owner, err
	}
	local, err := owner.tree.Local(art)
	if err != nil {
		return owner, err
	}
	local.Scale = float32(math.Abs(float64(spec.Scale)))
	local.Translation = [3]float32{0, 0, .1}
	if spec.CameraMode == 1 {
		local.Translation[2] = 28
	}
	if spec.Show == 4 {
		local.Rotation = privateSceneAmphibRotation()
	}
	if err = owner.tree.SetLocal(art, local); err != nil {
		return owner, err
	}
	if err = owner.constructEnvironment(); err != nil {
		return owner, err
	}
	if err = owner.applyAppearance(); err != nil {
		return owner, err
	}
	root, err := owner.sceneRoot()
	if err != nil {
		return owner, err
	}
	owner.phase = "scene setup: update properties, effects and transforms"
	if err = owner.tree.PrepareUnitProperties(root); err != nil {
		return owner, err
	}
	if err = owner.tree.RefreshLightScopes(root); err != nil {
		return owner, err
	}
	if err = owner.updateModel(root, 0, true); err != nil {
		return owner, err
	}
	owner.phase = "scene setup: trim scene tree"
	if err = owner.tree.HidePrivateCutTrees(root); err != nil {
		return owner, err
	}
	owner.membersComplete = true
	err = owner.constructTarget(process)
	return owner, err
}

func (s *PrivateScene) check() error {
	if s == nil || s.host == nil || s.assets == nil {
		return errors.New("private scene has no SDK owner")
	}
	h, err := preMenuOwner(s.provider)
	if err != nil {
		return err
	}
	if h != s.host || h.graphicsAssets != s.assets {
		return errors.New("private scene lost its application graphics owner")
	}
	return nil
}

func (s *PrivateScene) artRoot() (int, error)   { return s.resolveMember(&s.art) }
func (s *PrivateScene) sceneRoot() (int, error) { return s.resolveMember(&s.root) }
func (s *PrivateScene) resolveMember(slot *nap.CurrentAVSlot) (int, error) {
	tree, object, err := slot.Borrow().Resolve()
	if err != nil {
		return -1, err
	}
	if tree != s.tree {
		return -1, errors.New("private owning member left its physical namespace")
	}
	return object, nil
}

func privateSceneCString(value string) string {
	if end := strings.IndexByte(value, 0); end >= 0 {
		return value[:end]
	}
	return value
}

func (s *PrivateScene) constructActor() (err error) {
	s.phase = "scene setup: load KFM"
	s.kfm, err = s.assets.AcquireKFM(s.spec.KFM, 8)
	if err != nil {
		return err
	}
	if s.kfm == nil {
		return errors.New("scene setup: KFM is null")
	}
	tool := s.kfm.BorrowKFM()
	if err = s.kfm.ReleaseRoot(); err != nil {
		return err
	}
	s.kfm = nil
	directory, err := nap.CurrentActorSourceDirectory(s.spec.KFM)
	if err != nil {
		return err
	}
	var absent *nap.CurrentImport
	s.rawActor, _, err = absent.BindCurrentKFMReference(tool, directory)
	if err != nil {
		return err
	}
	base, _, err := tool.BasePath()
	if err != nil {
		return err
	}
	model, _, err := tool.ModelName()
	if err != nil {
		return err
	}
	s.phase = "scene setup: load initial model"
	s.body, err = s.assets.AcquirePlayerModel(privateSceneCString(base)+privateSceneCString(model), 0x24, nil)
	if err != nil {
		return err
	}
	if s.body == nil || s.body.Origin == nil {
		return errors.New("scene setup: initial model is null")
	}
	body, err := s.tree.AdoptCurrent(s.body.Origin)
	if err != nil {
		return err
	}
	if _, err = s.rawActor.RebindBody(body, body.Root()); err != nil {
		return err
	}
	if err = s.body.ReleaseRoot(); err != nil {
		return err
	}
	s.body = nil
	s.phase = "scene setup: retain actor"
	if err = s.actor.Set(s.rawActor); err != nil {
		return err
	}
	s.phase = "scene setup: load requested action"
	file, nonnull, err := s.rawActor.BorrowKFM().CurrentKFResource(s.spec.Action)
	if err != nil {
		return err
	}
	if nonnull {
		s.kf, err = s.assets.AcquireKF(file, 0x24)
		if err != nil {
			return err
		}
		if s.kf != nil {
			if !s.kf.BorrowSequence().IsNull() {
				if _, err = s.rawActor.LoadCurrentSequence(s.spec.Action, s.kf); err != nil {
					return err
				}
			}
			if err = s.kf.ReleaseRoot(); err != nil {
				return err
			}
			s.kf = nil
		}
	}
	s.phase = "scene setup: rebind art"
	if _, err = s.rawActor.RebindBody(s.artOrigin, s.artOrigin.Root()); err != nil {
		return fmt.Errorf("KFM %q action %d: %w", s.spec.KFM, s.spec.Action, err)
	}
	if s.rawActor.State().Desired != s.spec.Action {
		_, loaded, e := s.rawActor.LoadedSequence(s.spec.Action)
		if e != nil {
			return e
		}
		if s.spec.Action == nap.CurrentNoSequence || loaded {
			if err = s.rawActor.RequestSequence(s.spec.Action); err != nil {
				return err
			}
			s.rawActor.MarkCallbacksDirty()
		}
	}
	s.phase = "scene setup: start actor"
	return s.rawActor.AdvanceWithReceiver(0, nil)
}

func (s *PrivateScene) constructEnvironment() (err error) {
	s.phase = "scene setup: initialize environment"
	var root int
	if s.spec.Show == 0 {
		root = s.tree.NewNode("")
		ref, e := s.tree.AVReference(root)
		if e != nil {
			return e
		}
		if err = s.root.Set(ref); err != nil {
			return err
		}
		lights := s.host.graphicsLights
		if lights == nil || lights.failure != nil || lights.entityTree == nil {
			return errors.New("private scene lacks its existing EntWidgetLight")
		}
		light, e := lights.entityTree.EffectReference(lights.entityLight)
		if e != nil {
			return e
		}
		if err = s.tree.AttachEffectReference(root, light); err != nil {
			return err
		}
		if err = s.tree.RefreshLightScopes(root); err != nil {
			return err
		}
	} else {
		if s.spec.unitPortrait != nil {
			s.spec.Environment, err = s.unitPortraitEnvironment()
			if err != nil {
				return err
			}
		}
		if s.spec.Environment == "" {
			return errors.New("private environment has no actual SDK Art path")
		}
		s.environmentOutput, err = s.assets.Acquire(s.spec.Environment, 0x24)
		if err != nil {
			return err
		}
		if s.environmentOutput == nil || s.environmentOutput.Origin == nil {
			return errors.New("private environment returned NULL")
		}
		origin, e := s.tree.AdoptCurrent(s.environmentOutput.Origin)
		if e != nil {
			return e
		}
		root = origin.Root()
		ref, e := s.environmentOutput.RootReference()
		if e != nil {
			return e
		}
		if err = s.root.Set(ref); err != nil {
			return err
		}
		if err = s.environmentOutput.ReleaseRoot(); err != nil {
			return err
		}
		s.environmentOutput = nil
	}
	art, err := s.artRoot()
	if err != nil {
		return err
	}
	if s.coastalOrder {
		s.phase = "coastal backdrop insertion"
		if err = s.tree.InsertChildBeforeMarker(root, s.art.Borrow(), "PediaModelSlot"); err != nil {
			return err
		}
		s.phase = "coastal shadow visibility"
		return s.tree.HidePrivateShadows(root)
	}
	if s.spec.Show == 2 {
		s.phase = "scene setup: insert water first"
		return s.tree.InsertChildFirst(root, s.art.Borrow())
	}
	s.phase = "scene setup: attach art"
	return s.tree.Attach(root, art, false)
}

func (s *PrivateScene) applyAppearance() (err error) {
	s.phase = "45EF palette selection"
	s.palette, err = s.host.privateScenePaletteQueries(s.provider)
	if err != nil {
		return err
	}
	f := new(privateSceneAppearance)
	s.appearance = f
	palette, err := s.palette.PlayerColor()
	if err != nil {
		return err
	}
	primary, err := s.palette.PrimaryColor(palette)
	if err != nil {
		return err
	}
	s.phase = "scene setup: select primary color"
	f.primaryCall, err = s.assets.AcquireUnitColorTextureWithLane(primary, func(lane int) (float32, error) { return s.palette.ColorLane(primary, lane) }, &f.primary)
	if err != nil {
		return err
	}
	secondary, err := s.palette.SecondaryColor(palette)
	if err != nil {
		return err
	}
	s.phase = "scene setup: select secondary color"
	f.secondaryCall, err = s.assets.AcquireUnitColorTextureWithLane(secondary, func(lane int) (float32, error) { return s.palette.ColorLane(secondary, lane) }, &f.secondary)
	if err != nil {
		return err
	}
	decal, err := s.palette.Decal()
	if err != nil {
		return err
	}
	s.phase = "scene setup: load decal"
	f.decalPrefix, err = s.assets.AcquireFileSourceTexture(decal, nil, 0)
	if err != nil {
		return err
	}
	if err = f.decal.Set(f.decalPrefix); err != nil {
		return err
	}
	f.decalPrefix = nap.CurrentSourceTextureReference{}
	s.phase = "45F Art BASE0/Map6/Map2/Map7"
	if err = s.tree.ApplyPlayerTextureSources(s.artRoot, f.primary.Borrow(), f.decal.Borrow(), f.secondary.Borrow()); err != nil {
		return err
	}
	f.returned = true
	return s.finishAppearanceRelease()
}

func (s *PrivateScene) finishAppearanceRelease() error {
	f := s.appearance
	if f == nil {
		return nil
	}
	if !f.returned {
		return errors.New("private appearance retains an unfinished native call and its owning locals")
	}
	slots := [3]*nap.CurrentSourceTextureSlot{&f.decal, &f.secondary, &f.primary}
	for f.releasePhase < uint8(len(slots)) {
		if err := slots[f.releasePhase].Clear(); err != nil {
			return err
		}
		f.releasePhase++
	}
	s.appearance = nil
	return nil
}

func (s *PrivateScene) updateModel(root int, at float32, controllers bool) error {
	if actor := s.actor.Borrow(); actor != nil {
		return actor.UpdateModel(root, at, controllers)
	}
	return s.tree.Update(root, nap.CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
}

func (s *PrivateScene) DetachTarget() error {
	if err := s.check(); err != nil {
		return err
	}
	if s.targetConstruction != nil && s.targetConstruction.phase < 4 {
		return errors.Join(errors.New("private target constructor retains its pre-registration prefix"), s.failure)
	}
	if s.target != 0 {
		if err := s.renderer.DestroyPrivateSceneTarget(s.target); err != nil {
			return err
		}
		s.target = 0
	}
	s.detached = true
	return nil
}

func (s *PrivateScene) Close() error {
	if s == nil {
		return nil
	}
	if err := s.check(); err != nil {
		return err
	}
	if s.terminal {
		return nil
	}
	if !s.membersComplete || s.artOutput != nil || s.environmentOutput != nil || s.body != nil || s.kfm != nil || s.kf != nil || s.attachment != nil {
		return errors.Join(errors.New("private constructor retains its unfinished physical prefix"), s.failure)
	}
	if err := s.finishAppearanceRelease(); err != nil {
		return err
	}
	for s.terminalPhase < 5 {
		var err error
		switch s.terminalPhase {
		case 0:
			err = s.DetachTarget()
		case 1:
			if s.camera != nil {
				err = s.camera.Destroy()
			}
		case 2:
			err = s.actor.ReleaseMember()
		case 3, 4:
			slot := &s.root
			if s.terminalPhase == 4 {
				slot = &s.art
			}
			ref := slot.Borrow()
			if !ref.IsNull() {

				err = ref.Release()
			}
		}
		if err != nil {
			return err
		}
		s.terminalPhase++
	}
	s.terminal = true
	return nil
}

func (s *PrivateScene) clearColor() [4]float32 {
	if s.coastalOrder {
		return [4]float32{0.125, 0.206, 0.213, 1}
	}
	if s.spec.Show == 0 {
		return [4]float32{}
	}
	if s.spec.Show == 1 {
		return [4]float32{1, 1, 1, 1}
	}
	return [4]float32{math.Float32frombits(0x3f1e9e9f), math.Float32frombits(0x3f49c9ca), 1, 1}
}
