// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"path/filepath"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type ordinaryEffectModel struct {
	entityModelMetadata
	animation         *ordinaryEffectAnimation
	rootOwner         nap.CurrentAVSlot
	asset             *nap.CurrentAsset
	origin            *nap.CurrentImport
	tree              *nap.CurrentTree
	root              int
	source            any
	attachment        nap.CurrentAVSlot
	alphaState        nap.CurrentEntityAlphaState
	alpha             float32
	fields            presentation.UnitEntityFields
	renderClass       int32
	defaultSize       float32
	spatial           *presentation.EntitySpatialEntry
	spatialOwner      *presentation.EntitySpatialOwner
	canonicalSun      nap.CurrentEffectProvenance
	visible           func() (bool, error)
	readVisibilityDD  func() (byte, error)
	retiring, retired bool
}

type ordinaryEffectAcquire func(string, uint32) (*nap.CurrentAsset, error)
type ordinaryEffectKFMLoad func(*ordinaryEffectModel, string) error

func newOrdinaryEffectModel() *ordinaryEffectModel {
	m := &ordinaryEffectModel{root: -1, alpha: 1, fields: presentation.NewUnitEntityFields(), renderClass: 28, defaultSize: -1}
	m.fields.Flags = m.fields.Flags&^0x40 | 0x24
	return m
}

func acquireOrdinaryEffectModel(acquire ordinaryEffectAcquire, path string) (*ordinaryEffectModel, error) {
	m := newOrdinaryEffectModel()
	return m, m.acquire(acquire, path)
}

func (m *ordinaryEffectModel) acquire(acquire ordinaryEffectAcquire, path string) error {
	return m.load(acquire, nil, path)
}

func (m *ordinaryEffectModel) load(acquire ordinaryEffectAcquire, kfm ordinaryEffectKFMLoad, path string) error {

	if strings.EqualFold(filepath.Ext(path), ".kfm") {
		if kfm == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: KFM actor or callback is missing"}
		}
		return kfm(m, path)
	}
	if acquire == nil {
		return errors.New("ordinary effect has no canonical CURRENT acquisition")
	}
	asset, err := acquire(path, 0x24)
	if err != nil {
		return err
	}
	if asset == nil || asset.Origin == nil || asset.Origin.Tree() == nil || asset.Origin.Root() < 0 {
		return errors.New("ordinary effect acquisition has no physical CURRENT root")
	}
	m.asset, m.origin = asset, asset.Origin
	m.tree, m.root = asset.Origin.Tree(), asset.Origin.Root()
	return nil
}

func (m *ordinaryEffectModel) finishLoadedModel(rate float32, assets *nap.CurrentAssets, attach *nap.CurrentAttachServices) error {
	if m == nil {
		return errors.New("ordinary effect load suffix lacks its constructed model")
	}
	if m.animation == nil {
		if m.tree == nil || m.origin == nil || m.root < 0 {
			return errors.New("ordinary NIF load suffix lacks its physical CURRENT root")
		}
		if err := m.completeModelMetadata(nap.CurrentModelMetadataCall{
			Tree: m.tree, WalkRoot: m.root, CurrentRoot: func() int { return m.root }, Assets: assets, Attach: attach,
		}); err != nil {
			return err
		}
	}

	m.fields.Visible(true)
	m.fields.Time, m.fields.PoseDelta, m.fields.PoseTime = 0, 0, 0
	m.fields.Flags |= 4
	m.fields.Rate = rate
	return nil
}

func (m *ordinaryEffectModel) readMaxStop(clock *ordinaryEffectClock) error {
	if m == nil || m.tree == nil || m.root < 0 || clock == nil {
		return errors.New("effect: end time query needs a model root and clock")
	}
	stop, err := m.tree.MaxControllerStop(m.root)
	clock.maxStop = stop
	return err
}

func ordinaryEffectPlacement(point [3]float32, angle float32) (lsystem.DefinitionTransform, error) {
	if !effectFinite(angle) || angle <= -0x1p63 || angle >= 0x1p63 {
		return lsystem.DefinitionTransform{}, errors.New("ordinary effect angle exceeds finite FSINCOS admission")
	}
	for _, x := range point {
		if !effectFinite(x) {
			return lsystem.DefinitionTransform{}, errors.New("ordinary effect position exceeds finite admission")
		}
	}
	sn, cs := pc24.SinCos(float64(angle))
	return lsystem.DefinitionTransform{
		Rotation:    [9]float32{cs, sn, 0, -sn, cs, 0, 0, 0, 1},
		Translation: point,
		Scale:       1,
	}, nil
}

func (m *ordinaryEffectModel) preparePlacement(profile nap.EffectConstructionProfile, input lsystem.DefinitionTransform, effectScale float32) error {
	if m == nil || m.tree == nil || m.root < 0 {
		return errors.New("ordinary effect placement lacks its physical CURRENT root")
	}
	local, err := m.tree.Local(m.root)
	if err != nil {
		return err
	}
	local.Translation = [3]float32{profile.AVOrigin.X, profile.AVOrigin.Y, profile.AVOrigin.Z}
	if err = m.tree.SetLocal(m.root, local); err != nil {
		return err
	}

	m.fields.TargetScale = float32(pc24.Mul(float64(effectScale), float64(input.Scale)))
	local.Rotation = input.Rotation
	return m.tree.SetLocal(m.root, local)
}

func (m *ordinaryEffectModel) applyScale(base float64) error {
	if m == nil || m.tree == nil || m.root < 0 {
		return errors.New("ordinary effect scale lacks its physical CURRENT root")
	}
	local, err := m.tree.Local(m.root)
	if err != nil {
		return err
	}
	changed, scaleErr := m.fields.ModelScale(&local, base)
	if changed {

		err = m.tree.SetLocal(m.root, local)
	}
	return errors.Join(scaleErr, err)
}
