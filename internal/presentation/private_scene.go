// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func LeaderFrameSeconds(seconds float32) float32 {
	if seconds < 0 {
		return 0
	}
	if seconds > .2 {
		return .2
	}
	return seconds
}

type PrivateSceneIdentity struct {
	Frame              *gfc.Frame
	Screen, Allocation uint64
}

func (id PrivateSceneIdentity) Same(other PrivateSceneIdentity) bool {
	return id.Frame != nil && other.Frame != nil && id.Frame.SameOwner(other.Frame) &&
		id.Screen == other.Screen && id.Allocation == other.Allocation
}

type PrivateSceneTarget uint64

type PrivateSceneTargetSpec struct {
	Identity                          PrivateSceneIdentity
	Width, Height                     int32
	AllocationWidth, AllocationHeight int32
	Clear                             [4]float32
	Transparent                       bool
	Alpha                             *PrivateSceneTargetAlpha
	Images                            *PrivateSceneTargetImages
	Display                           PrivateSceneImageDisplay
}

type PrivateSceneDraw struct{ borrow *privateSceneDrawBorrow }

type privateSceneDrawBorrow struct {
	active           bool
	model            *PrivateSceneModelInputs
	tree             *nap.CurrentTree
	root             int
	pass             *nap.CurrentCullPass
	alpha            nap.CurrentAlphaAccumulatorReference
	captureKnown     bool
	camera           nap.CurrentCameraState
	world            lsystem.DefinitionTransform
	constructorLight nap.CurrentEffectProvenance
}

type PrivateSceneModelInputs struct {
	Light                *nap.CurrentLightCapture
	UnitLight, MechLight *nap.CurrentLightCapture
	Primary              [4]float32
	Camera               nap.CurrentShaderDrawCamera
}

func (m PrivateSceneModelInputs) WithDraw(tree *nap.CurrentTree, root int, pass *nap.CurrentCullPass,
	captured nap.CurrentAlphaAccumulatorReference, captureKnown bool,
	camera nap.CurrentCameraState, world lsystem.DefinitionTransform, consume func(PrivateSceneDraw) error) error {
	if consume == nil {
		return errors.New("private model DRAW has no receiver")
	}
	return WithPrivateSceneDraw(tree, root, pass, captured, captureKnown, camera, world, m.Light.Provenance(), func(d PrivateSceneDraw) error {
		d.borrow.model = &m
		return consume(d)
	})
}

func (d PrivateSceneDraw) ModelInputs() (*PrivateSceneModelInputs, error) {
	if d.borrow == nil || !d.borrow.active {
		return nil, errors.New("private DRAW borrow has ended")
	}
	return d.borrow.model, nil
}

func WithPrivateSceneDraw(tree *nap.CurrentTree, root int, pass *nap.CurrentCullPass,
	captured nap.CurrentAlphaAccumulatorReference, captureKnown bool,
	camera nap.CurrentCameraState, world lsystem.DefinitionTransform,
	constructorLight nap.CurrentEffectProvenance, consume func(PrivateSceneDraw) error) error {
	if tree == nil || root < 0 || pass == nil || consume == nil {
		return errors.New("private DRAW requires its completed physical scene/cull and receiver")
	}
	if !captureKnown {
		return errors.New("private DRAW has no actual pre-cull accumulator capture")
	}
	if _, err := pass.Projection(); err != nil {
		return err
	}
	b := &privateSceneDrawBorrow{active: true, tree: tree, root: root, pass: pass,
		alpha: captured, captureKnown: captureKnown, camera: camera, world: world, constructorLight: constructorLight}
	defer func() { *b = privateSceneDrawBorrow{} }()
	return consume(PrivateSceneDraw{borrow: b})
}

func (d PrivateSceneDraw) AlphaInput() (*nap.CurrentCullPass, nap.CurrentAlphaAccumulatorReference, error) {
	b := d.borrow
	if b == nil || !b.active || !b.captureKnown || b.pass == nil {
		return nil, nap.CurrentAlphaAccumulatorReference{}, errors.New("private DRAW accumulator borrow has ended or was not captured")
	}
	if _, err := b.pass.Projection(); err != nil {
		return nil, nap.CurrentAlphaAccumulatorReference{}, err
	}
	return b.pass, b.alpha, nil
}

func (d PrivateSceneDraw) Observe() (*nap.CurrentTree, int, nap.CurrentCullProjection, nap.CurrentCameraState, lsystem.DefinitionTransform, nap.CurrentEffectProvenance, error) {
	if d.borrow == nil || !d.borrow.active || d.borrow.tree == nil {
		return nil, -1, nap.CurrentCullProjection{}, nap.CurrentCameraState{}, lsystem.DefinitionTransform{}, nap.CurrentEffectProvenance{}, errors.New("private DRAW borrow has ended")
	}
	b := d.borrow
	projection, err := b.pass.Projection()
	if err != nil {
		return nil, -1, nap.CurrentCullProjection{}, nap.CurrentCameraState{}, lsystem.DefinitionTransform{}, nap.CurrentEffectProvenance{}, err
	}
	return b.tree, b.root, projection, b.camera, b.world, b.constructorLight, nil
}

type PrivateSceneRenderer interface {
	CreatePrivateSceneTarget(PrivateSceneTargetSpec) (PrivateSceneTarget, error)
	DrawPrivateSceneTarget(PrivateSceneTarget, PrivateSceneDraw) error
	DestroyPrivateSceneTarget(PrivateSceneTarget) error
}
