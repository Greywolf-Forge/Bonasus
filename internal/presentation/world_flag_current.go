// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
)

type WorldFlagCurrentOwner struct {
	assets               *nap.CurrentAssets
	process              *nap.EffectIssuer
	clock                *nap.InlineTimeCache
	pageMax              int32
	fields               UnitEntityFields
	tree                 *nap.CurrentTree
	outer, glow          nap.CurrentAVSlot
	main, coin           *worldFlagCurrentActor
	mainLocal, coinLocal nap.CurrentAVSlot
	constructing         *worldFlagCurrentActor
	glowOutput           *nap.CurrentAsset
	glowOrigin           *nap.CurrentImport
	glowReference        nap.AssetRef
	glowFile             string
	phase                string
	failure              error
	building, retired    bool
	retirePhase          uint8
	appearance           *worldFlagAppearanceFrame
	coinLayers           []uint16
	stack                *flagStack
}

type worldFlagCurrentActor struct {
	wrapper                     *CurrentAnimationWrapper
	actor                       *nap.CurrentActor
	kfm                         *nap.CurrentKFMSource
	body                        *nap.CurrentAsset
	origin                      *nap.CurrentImport
	kfmReference, bodyReference nap.AssetRef
	kfmFile, bodyFile           string
	role                        string
}

type WorldFlagCurrent struct {
	Tree                                        *nap.CurrentTree
	Outer                                       int
	Main, Coin, Glow                            nap.CurrentView
	MainActor, CoinActor                        nap.CurrentActorView
	MainKFM, CoinKFM, MainNIF, CoinNIF, GlowNIF nap.AssetRef
	MainFile, CoinFile, GlowFile                string
	Time                                        float32
	CoinLayers                                  []uint16
}

func NewWorldFlagCurrentOwner(assets *nap.CurrentAssets, clock *nap.InlineTimeCache, pageMax int32) (*WorldFlagCurrentOwner, error) {
	if assets == nil || clock == nil {
		return nil, errors.New("WorldFlag requires the application CURRENT assets and clock")
	}
	process, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return nil, err
	}
	fields := NewUnitEntityFields()
	fields.Flags |= 4
	return &WorldFlagCurrentOwner{assets: assets, process: process, clock: clock, pageMax: pageMax, fields: fields}, nil
}

func (w *WorldFlagCurrentOwner) Fields() *UnitEntityFields { return &w.fields }
func (w *WorldFlagCurrentOwner) Tree() *nap.CurrentTree    { return w.tree }
func (w *WorldFlagCurrentOwner) Root() (int, error) {
	_, root, err := w.outer.Borrow().Resolve()
	return root, err
}
func (w *WorldFlagCurrentOwner) require() error {
	if w == nil || w.retired {
		return errors.New("WorldFlag reached a missing or retired model")
	}
	if w.failure != nil {
		return w.failure
	}
	return nil
}
func (w *WorldFlagCurrentOwner) failed(err error) error {
	if err != nil && w.failure == nil {
		w.failure = fmt.Errorf("WorldFlag %s: %w", w.phase, err)
	}
	if err != nil {
		return w.failure
	}
	return nil
}

func (w *WorldFlagCurrentOwner) BeginRebuild(src WorldFlag) (err error) {
	if err = w.require(); err != nil {
		return err
	}
	if w.building {
		return errors.New("world flag: previous build is unfinished")
	}
	w.building = true
	defer func() { err = w.failed(err) }()
	w.phase = "world flag: release previous coin wrapper"
	if err = w.releaseStack(); err != nil {
		return err
	}
	if w.coin != nil {
		if err = w.coin.destroy(); err != nil {
			return err
		}
		w.coin = nil
	}
	w.phase = "world flag: release previous main wrapper"
	if w.main != nil {
		if err = w.main.destroy(); err != nil {
			return err
		}
		w.main = nil
	}
	w.phase = "world flag: create root and store base"
	w.tree = w.process.NewCurrentTree(w.clock)
	outer := w.tree.NewNodeWithCapacity("", 3)
	ref, err := w.tree.AVReference(outer)
	if err != nil {
		return err
	}
	if err = w.outer.Set(ref); err != nil {
		return err
	}
	w.fields.Visible(true)
	w.phase = "world flag: acquire glow " + src.GlowNIF
	w.glowOutput, err = w.assets.Acquire(src.GlowNIF, 0x24)
	if err != nil {
		return err
	}
	if w.glowOutput == nil || w.glowOutput.Origin == nil {
		return errors.New("Glow acquisition has no physical output")
	}
	w.glowOrigin, err = w.tree.AdoptCurrent(w.glowOutput.Origin)
	if err != nil {
		return err
	}
	w.glowFile, w.glowReference = w.glowOutput.Path, w.glowOutput.Reference
	ref, err = w.glowOutput.RootReference()
	if err != nil {
		return err
	}
	w.phase = "world flag: retain glow"
	if err = w.glow.Set(ref); err != nil {
		return err
	}
	w.phase = "world flag: release glow output"
	if err = w.glowOutput.ReleaseRoot(); err != nil {
		return err
	}
	w.glowOutput = nil
	glow := w.glowOrigin.Root()
	if err = w.tree.Hide(glow, !src.Selected); err != nil {
		return err
	}
	w.phase = "world flag: get glow depth property"
	depth, found, err := w.tree.LocalPropertyReference(glow, "NiZBufferProperty")
	if err != nil {
		return err
	}
	if !found {
		depth, err = w.process.NewCurrentProperty("NiZBufferProperty")
		if err != nil {
			return err
		}
		if err = w.tree.AttachPropertyReference(glow, depth); err != nil {
			return err
		}
	}
	if err = depth.MaskFlags(0xffed, 0x000d); err != nil {
		return err
	}
	w.phase = "world flag: refresh glow properties"
	if err = w.tree.PrepareUnitProperties(glow); err != nil {
		return err
	}
	if err = w.tree.Attach(outer, glow, true); err != nil {
		return err
	}
	if err = w.scale(glow, src.GlowScale); err != nil {
		return err
	}
	w.phase = "world flag: build main actor " + src.Appearance.KFM
	w.constructing = &worldFlagCurrentActor{kfmFile: src.Appearance.KFM, role: "Main"}
	if err = w.constructActor(w.constructing); err != nil {
		return err
	}
	w.main, w.constructing = w.constructing, nil

	ref, err = w.tree.AVReference(w.main.origin.Root())
	if err != nil {
		return err
	}
	if err = w.mainLocal.Set(ref); err != nil {
		return err
	}
	if err = w.scale(w.main.origin.Root(), src.Scale); err != nil {
		return err
	}
	if err = w.tree.Attach(outer, w.main.origin.Root(), true); err != nil {
		return err
	}
	w.phase = "world flag: select main action zero " + w.main.bodyFile
	if _, err = w.main.wrapper.SelectSequence(0, false); err != nil {
		return err
	}
	w.phase = "world flag: build coin actor " + src.CoinKFM
	w.constructing = &worldFlagCurrentActor{kfmFile: src.CoinKFM, role: "Coin"}
	if err = w.constructActor(w.constructing); err != nil {
		return err
	}
	w.coin, w.constructing = w.constructing, nil
	ref, err = w.tree.AVReference(w.coin.origin.Root())
	if err != nil {
		return err
	}
	if err = w.coinLocal.Set(ref); err != nil {
		return err
	}
	if err = w.scale(w.coin.origin.Root(), src.CoinScale); err != nil {
		return err
	}
	if err = w.tree.Attach(w.main.origin.Root(), w.coin.origin.Root(), true); err != nil {
		return err
	}
	w.phase = "world flag: select coin action zero " + w.coin.bodyFile
	if _, err = w.coin.wrapper.SelectSequence(0, false); err != nil {
		return err
	}
	w.coinLayers = []uint16{0}
	return nil
}

func (w *WorldFlagCurrentOwner) constructActor(a *worldFlagCurrentActor) error {
	var err error
	w.phase = a.role + "world flag: acquire KFM " + a.kfmFile
	a.kfm, err = w.assets.AcquireKFM(a.kfmFile, 8)
	if err != nil {
		return err
	}
	if a.kfm == nil {
		return errors.New("world flag: cannot construct actor without KFM")
	}
	tool := a.kfm.BorrowKFM()
	a.kfmReference = a.kfm.Reference

	w.phase = a.role + "world flag: release KFM output " + a.kfmFile
	if err = a.kfm.ReleaseRoot(); err != nil {
		return err
	}
	a.kfm = nil
	directory, err := nap.CurrentActorSourceDirectory(a.kfmFile)
	if err != nil {
		return err
	}
	w.phase = a.role + "world flag: construct actor with borrowed KFM " + a.kfmFile
	var absent *nap.CurrentImport
	a.actor, _, err = absent.BindCurrentKFMReference(tool, directory)
	if err != nil {
		return err
	}
	a.wrapper, err = NewCurrentAnimationWrapper(a.actor, w.assets, w.pageMax)
	if err != nil {
		return err
	}
	a.bodyFile, err = WorldFlagModel(tool)
	if err != nil {
		return err
	}
	w.phase = a.role + "world flag: acquire body " + a.bodyFile
	a.body, err = w.assets.AcquirePlayerModel(a.bodyFile, 0x24, nil)
	if err != nil {
		return err
	}
	if a.body == nil || a.body.Origin == nil {
		return errors.New("world flag: body was never acquired")
	}
	a.bodyReference = a.body.Reference
	a.origin, err = w.tree.AdoptCurrent(a.body.Origin)
	if err != nil {
		return err
	}
	w.phase = a.role + "world flag: rebind body " + a.bodyFile
	if _, err = a.actor.RebindBody(a.origin, a.origin.Root()); err != nil {
		return err
	}
	w.phase = a.role + "world flag: release body output " + a.bodyFile
	if err = a.body.ReleaseRoot(); err != nil {
		return err
	}
	a.body = nil
	w.phase = a.role + "world flag: preload actions " + a.kfmFile
	return a.wrapper.PreloadAll(false)
}

func flagCString(value string) string {
	if at := strings.IndexByte(value, 0); at >= 0 {
		return value[:at]
	}
	return value
}
func (w *WorldFlagCurrentOwner) scale(object int, scale float32) error {
	local, err := w.tree.Local(object)
	if err != nil {
		return err
	}
	local.Scale = scale
	return w.tree.SetLocal(object, local)
}
func (w *WorldFlagCurrentOwner) EndRebuild() (err error) {
	if err = w.require(); err != nil {
		return err
	}
	if !w.building {
		return errors.New("world flag: no build to resume")
	}
	defer func() { err = w.failed(err) }()
	w.phase = "world flag: release local coin"
	if err = w.coinLocal.Clear(); err != nil {
		return err
	}
	w.phase = "world flag: release local main"
	if err = w.mainLocal.Clear(); err != nil {
		return err
	}
	w.building = false
	return nil
}

func (w *WorldFlagCurrentOwner) BeginUnits() error {
	if err := w.require(); err != nil {
		return err
	}
	if w.coin == nil {
		return w.failed(errors.New("world flag: cannot reset an uninitialized coin"))
	}
	w.phase = "world flag: reset coin " + w.coin.kfmFile
	return w.failed(w.coin.actor.Reset())
}
func (w *WorldFlagCurrentOwner) FinishUnits(coins []int, badge FlagBadge) (err error) {
	if err = w.require(); err != nil {
		return err
	}
	defer func() { err = w.failed(err) }()
	w.coinLayers = nil
	activate := func(id, priority int) (bool, error) {
		if id < 0 || id >= int(nap.CurrentNoSequence) {
			return false, errors.New("Coin action exceeds physical sequence field")
		}
		w.phase = fmt.Sprintf("world flag: coin action %d priority %d %s", id, priority, w.coin.bodyFile)
		accepted, err := w.coin.wrapper.ActivateAdditionalSequence(uint16(id), nap.CurrentActivation{Priority: int8(priority), Weight: 1}, false)
		if err == nil && accepted {
			w.coinLayers = append(w.coinLayers, uint16(id))
		}
		return accepted, err
	}
	for index, id := range coins {
		if _, err = activate(id, index); err != nil {
			return err
		}
	}

	if badge > FlagTrainedLeader {
		return fmt.Errorf("invalid flag badge %d", badge)
	}
	if _, err = activate(95+int(badge), 0); err != nil {
		return err
	}
	for slot := len(coins); ; slot++ {
		accepted, err := activate((slot+1)*10, slot)
		if err != nil {
			return err
		}
		if !accepted {
			break
		}
	}
	w.phase = fmt.Sprintf("world flag: advance coin animation (%g) %s", w.fields.PoseTime, w.coin.bodyFile)
	if err = w.coin.actor.AdvanceWithReceiver(float64(w.fields.PoseTime), nil); err != nil {
		return err
	}
	root, err := w.Root()
	if err != nil {
		return err
	}
	w.phase = "world flag: refresh animated model"
	return w.tree.Update(root, nap.CurrentUpdate{Time: w.fields.PoseTime, VisitHidden: true, Controllers: true})
}

func (a *worldFlagCurrentActor) destroy() error {
	if a == nil {
		return nil
	}
	if a.kfm != nil || a.body != nil {
		return errors.New("world flag: actor acquisition has unfinished output")
	}
	if a.wrapper != nil {
		return a.wrapper.Destroy()
	}
	if a.actor != nil {
		return a.actor.Destroy()
	}
	return nil
}

func (w *WorldFlagCurrentOwner) Destroy() error { return w.RetireWith(nil, nil) }

func (w *WorldFlagCurrentOwner) RetireWith(beforeRoot, afterRoot func() error) (err error) {
	if w == nil || w.retired {
		return nil
	}
	if w.appearance != nil {
		if err = w.finishAppearanceRelease(); err != nil {
			return fmt.Errorf("WorldFlag appearance cleanup pending: %w", err)
		}
	}
	if w.building || w.constructing != nil || w.glowOutput != nil {
		return fmt.Errorf("WorldFlag retains unfinished %s; cleanup is pending: %w", w.phase, w.failure)
	}
	if w.retirePhase == 0 {
		if err = w.releaseStack(); err != nil {
			return fmt.Errorf("WorldFlag count terminal: %w", err)
		}
		if w.coin != nil {
			if err = w.coin.destroy(); err != nil {
				return fmt.Errorf("WorldFlag Coin terminal: %w", err)
			}
			w.coin = nil
		}
		w.retirePhase++
	}
	if w.retirePhase == 1 {
		if err = w.glow.Clear(); err != nil {
			return fmt.Errorf("WorldFlag Glow member terminal: %w", err)
		}
		w.retirePhase++
	}
	if w.retirePhase == 2 {
		if beforeRoot != nil {
			if err = beforeRoot(); err != nil {
				return err
			}
		} else if w.fields.Descriptor != nil {
			return errors.New("WorldFlag base terminal lacks its actual spatial unregister receiver")
		}
		w.retirePhase++
	}
	if w.retirePhase == 3 {
		if err = w.outer.Clear(); err != nil {
			return fmt.Errorf("WorldFlag outer terminal: %w", err)
		}
		w.retirePhase++
	}
	if w.retirePhase == 4 {
		if afterRoot != nil {
			if err = afterRoot(); err != nil {
				return err
			}
		}
		w.retirePhase++
	}
	if w.main != nil {
		if err = w.main.destroy(); err != nil {
			return fmt.Errorf("WorldFlag Main terminal: %w", err)
		}
		w.main = nil
	}
	w.retired = true
	return nil
}

func (w *WorldFlagCurrentOwner) Pose(animationDisabled bool, flagScale float32) error {
	return w.PoseWith(w.fields.PoseTime, func() (bool, error) { return animationDisabled, nil }, func() (float32, error) { return flagScale, nil })
}

func (w *WorldFlagCurrentOwner) PoseWith(coinTime float32, animationDisabled func() (bool, error), flagScale func() (float32, error)) (err error) {
	if err = w.require(); err != nil {
		return err
	}
	defer func() { err = w.failed(err) }()
	if w.coin == nil || w.main == nil {
		return errors.New("WorldFlag POSE lost its Main/Coin wrappers")
	}
	w.phase = fmt.Sprintf("world flag: advance coin pose (%g) %s", coinTime, w.coin.bodyFile)
	if err = w.coin.actor.AdvanceWithReceiver(float64(coinTime), nil); err != nil {
		return err
	}
	if w.fields.Flags&0x2000 == 0 {
		if animationDisabled == nil {
			return errors.New("WorldFlag Main POSE lacks actual Host+110")
		}
		disabled, e := animationDisabled()
		if e != nil {
			return e
		}
		if !disabled && w.fields.Flags&4 != 0 {
			w.phase = fmt.Sprintf("world flag: advance main pose (%g) %s", w.fields.PoseTime, w.main.bodyFile)
			if err = w.main.actor.AdvanceWithReceiver(float64(w.fields.PoseTime), nil); err != nil {
				return err
			}
			w.fields.Flags |= 2
		}
	}
	root, err := w.Root()
	if err != nil {
		return err
	}
	w.phase = "world flag: get FLAG_SCALE"
	if flagScale == nil {
		return errors.New("world flag: scale query is missing")
	}
	scale, err := flagScale()
	if err != nil {
		return err
	}
	local, err := w.tree.Local(root)
	if err != nil {
		return err
	}
	changed, err := w.fields.ModelScale(&local, float64(scale))
	if changed {
		err = errors.Join(err, w.tree.SetLocal(root, local))
	}
	if err != nil {
		return err
	}
	if w.fields.Flags&6 != 0 {
		w.phase = "world flag: refresh outer model"
		if err = w.tree.Update(root, nap.CurrentUpdate{Time: w.fields.PoseTime, VisitHidden: true, Controllers: true}); err != nil {
			return err
		}
	}
	return nil
}

func (w *WorldFlagCurrentOwner) Snapshot(process *ParticleProcess) (*WorldFlagCurrent, error) {
	v, err := w.preparedMetadata()
	if err != nil {
		return nil, err
	}
	if v.Tree, err = CloneCurrentTree(w.tree, new(nap.InlineTimeCache), process); err != nil {
		return nil, err
	}
	return v, v.Validate()
}

func (w *WorldFlagCurrentOwner) preparedMetadata() (*WorldFlagCurrent, error) {
	if err := w.require(); err != nil {
		return nil, err
	}
	if w.building || w.main == nil || w.coin == nil || w.glowOrigin == nil {
		return nil, errors.New("world flag: cannot publish an incomplete build")
	}
	outer, err := w.Root()
	if err != nil {
		return nil, err
	}
	v := &WorldFlagCurrent{Outer: outer, Time: w.fields.PoseTime,
		MainKFM: w.main.kfmReference, CoinKFM: w.coin.kfmReference,
		MainNIF: w.main.bodyReference, CoinNIF: w.coin.bodyReference, GlowNIF: w.glowReference,
		MainFile: w.main.bodyFile, CoinFile: w.coin.bodyFile, GlowFile: w.glowFile,
		CoinLayers: slices.Clone(w.coinLayers)}
	if v.Main, err = w.main.origin.View(w.main.origin.Root(), outer); err != nil {
		return nil, err
	}
	if v.Coin, err = w.coin.origin.View(w.coin.origin.Root(), outer); err != nil {
		return nil, err
	}
	if v.Glow, err = w.glowOrigin.View(w.glowOrigin.Root(), outer); err != nil {
		return nil, err
	}
	if v.MainActor, err = w.tree.ActorView(w.main.actor); err != nil {
		return nil, err
	}
	if v.CoinActor, err = w.tree.ActorView(w.coin.actor); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *WorldFlagCurrent) Validate() error {
	if v == nil {
		return errors.New("WorldFlag snapshot lacks its actual outer root")
	}
	return v.validateTree(v.Tree)
}

func (v *WorldFlagCurrent) validateTree(tree *nap.CurrentTree) error {
	if v == nil || tree == nil || v.Outer < 0 {
		return errors.New("WorldFlag snapshot lacks its actual outer root")
	}
	if _, err := v.MainActor.Resolve(tree); err != nil {
		return fmt.Errorf("WorldFlag Main association: %w", err)
	}
	if _, err := v.CoinActor.Resolve(tree); err != nil {
		return fmt.Errorf("WorldFlag Coin association: %w", err)
	}
	for _, edge := range []struct {
		view   nap.CurrentView
		parent int
	}{{v.Glow, v.Outer}, {v.Main, v.Outer}, {v.Coin, v.Main.Root}} {
		if edge.view.Space != v.Outer {
			return errors.New("WorldFlag view changed the physical outer coordinate frame")
		}
		parent, err := tree.Parent(edge.view.Root)
		if err != nil {
			return err
		}
		if parent != edge.parent {
			return errors.New("WorldFlag snapshot lost physical Glow/Main/Coin parentage")
		}
	}
	return nil
}

func (w *WorldFlagCurrentOwner) CapturePreparedRenderPacket(camera WorldFrame) (*WorldFlagRenderPacket, error) {
	header, err := w.preparedMetadata()
	if err != nil {
		return nil, err
	}
	if err := header.validateTree(w.tree); err != nil {
		return nil, err
	}
	packet := &WorldFlagRenderPacket{header: header, camera: camera}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	packet.tail = w.tree.VisitCurrentDrawObjects(header.Outer, func(item nap.CurrentDrawObject) (err error) {
		defer func() {
			if err != nil {
				packet.failedItem, packet.hasFailedItem = item, true
			}
		}()
		if item.Particle {
			return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Flag CURRENT particle%d needs its actual typed receiver", item.Object)}
		}
		if item.View.Root != header.Outer || item.View.Space != -1 {
			return errors.New("Flag traversal lost its actual world-space outer view")
		}
		switch item.View.Import {
		case header.Main.Import, header.Coin.Import, header.Glow.Import:

		case -1:
			if w.stack == nil {
				return errors.New("Flag draw lacks its generated text owner")
			}
			for _, layer := range []*flagTextLayer{&w.stack.main, &w.stack.border} {
				branch := layer.node.Borrow()
				_, id, err := branch.Resolve()
				if err != nil {
					return err
				}
				if w.tree.VisibleFrom(id, item.Object) {
					row, err := w.tree.CapturePreparedGeneratedGeometryDraw(item, branch, eye, basis)
					if err != nil {
						return err
					}
					packet.rows = append(packet.rows, ordinaryRenderRow{generated: row})
					return nil
				}
			}
			return errors.New("Flag generated Geometry outside its text layers")
		default:
			return &nap.UnsupportedCurrent{Operation: "Flag draw reached an unqualified attached import"}
		}
		family, err := w.tree.ClassifyCurrentRigidDraw(item)
		if err != nil {
			return err
		}
		switch family {
		case nap.CurrentRigidDrawSource:
			row, err := w.tree.CaptureCurrentRigidDraw(item, eye, basis)
			if err != nil {
				return err
			}
			packet.rows = append(packet.rows, ordinaryRenderRow{rigid: row})
		case nap.CurrentRigidDrawDefaultSkin:
			w.tree.PrepareCurrentBaseTexturePublication(item.Object)
			row, err := w.tree.CaptureCurrentSkinCPUDraw(item, eye, basis)
			if err != nil {
				return err
			}
			packet.rows = append(packet.rows, ordinaryRenderRow{skinCPU: row})
		case nap.CurrentRigidDrawNamed:

			row, err := w.tree.CaptureCurrentNamedRigidDraw(item, eye, basis)
			if err != nil {
				return err
			}
			packet.rows = append(packet.rows, ordinaryRenderRow{namedRigid: row})
		case nap.CurrentRigidDrawSkin:

			row, err := w.tree.CaptureCurrentNamedSkinDraw(item, eye, basis)
			if err != nil {
				return err
			}
			packet.rows = append(packet.rows, ordinaryRenderRow{namedSkin: row})
		default:
			return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Flag packet DRAW needs its typed physical family%d receiver at Geometry%d", family, item.Object)}
		}
		return nil
	})
	return packet, nil
}

func WorldFlagModel(tool nap.CurrentKFMReference) (string, error) {

	base, _, err := tool.BasePath()
	if err != nil {
		return "", err
	}
	model, _, err := tool.ModelName()
	if err != nil {
		return "", err
	}
	return flagCString(base) + flagCString(model), nil
}
