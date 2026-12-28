// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"errors"
)

type signModelRoot struct {
	tree                                *nap.CurrentTree
	billboard                           nap.CurrentAVSlot
	owner, argument, constructorLocal   nap.CurrentAVSlot
	asset                               *nap.CurrentAsset
	acquireCleanup                      interface{ FinishCleanup() error }
	depth                               nap.CurrentPropertyReference
	started, assemblyStarted, assembled bool
	failure                             error
}

func (m *signModelRoot) fail(err error) error {
	if m.failure == nil {
		m.failure = err
	}
	return m.failure
}

func (m *signModelRoot) initializeBillboard(tree *nap.CurrentTree) error {
	if m == nil || tree == nil {
		return errors.New("Sign Billboard lacks its retained owner/namespace")
	}
	if m.failure != nil {
		return m.failure
	}
	if m.started {
		return errors.New("Sign Billboard construction already entered")
	}
	m.started, m.tree = true, tree
	object, err := tree.NewBillboardNode("")
	if err != nil {
		return m.fail(err)
	}
	ref, err := tree.AVReference(object)
	if err != nil {
		return m.fail(err)
	}
	if err = m.billboard.Set(ref); err != nil {
		return m.fail(err)
	}
	if err = tree.MaskBillboardMode(object, 0xfffa, 2); err != nil {
		return m.fail(err)
	}
	return nil
}

type signGraphCalls struct {
	assets       *nap.CurrentAssets
	owner        int32
	artPath      func() (string, error)
	primaryColor func() ([4]float32, error)
	plotPoint    func() ([3]float32, error)
	globalFog    func(nap.CurrentAVReference) error
}

func (m *signModelRoot) assemble(fontRoot nap.CurrentAVReference, calls signGraphCalls, scale signScale) error {
	if m == nil || !m.started || m.tree == nil {
		return errors.New("Sign graph lacks its reached constructor")
	}
	if m.failure != nil {
		return m.failure
	}
	if m.assemblyStarted {
		return errors.New("Sign graph assembly already entered")
	}
	m.assemblyStarted = true
	fontTree, font, err := fontRoot.Resolve()
	if err != nil {
		return m.fail(err)
	}
	if fontTree != m.tree {
		return m.fail(errors.New("Sign FFont root belongs to another namespace"))
	}
	local, err := m.tree.Local(font)
	if err != nil {
		return m.fail(err)
	}
	local.Scale = scale.text
	if err = m.tree.SetLocal(font, local); err != nil {
		return m.fail(err)
	}
	if calls.assets == nil || calls.artPath == nil {
		return m.fail(errors.New("Sign graph lacks its actual asset/ArtInfo receiver"))
	}
	path, err := calls.artPath()
	if err != nil {
		return m.fail(err)
	}
	m.asset, err = calls.assets.Acquire(path, 0x24)
	if err != nil {

		errors.As(err, &m.acquireCleanup)
		return m.fail(err)
	}
	if m.asset == nil {
		return m.fail(errors.New("Sign asset acquisition returned no owning output"))
	}
	ref, err := m.asset.RootReference()
	if err != nil {
		return m.fail(err)
	}
	if _, err = m.tree.AdoptCurrentOwned(m.asset.Origin); err != nil {
		return m.fail(err)
	}
	assetTree, art, err := ref.Resolve()
	if err != nil {
		return m.fail(err)
	}
	if assetTree != m.tree {
		return m.fail(errors.New("Sign acquired art was not transferred to its namespace"))
	}
	local, err = m.tree.Local(art)
	if err != nil {
		return m.fail(err)
	}
	local.Scale = scale.plate
	if err = m.tree.SetLocal(art, local); err != nil {
		return m.fail(err)
	}
	marker := m.tree.Find(art, "StrategyTextMarker")
	if marker >= 0 && !m.tree.IsNode(marker) {
		marker = -1
	}
	rgba := [4]float32{0, 0, 0, 1}
	if calls.owner != -1 {
		if calls.primaryColor == nil {
			return m.fail(errors.New("Sign graph reached absent primary color receiver"))
		}
		rgba, err = calls.primaryColor()
		if err != nil {
			return m.fail(err)
		}
	}
	if err = m.tree.SetGeometryEmissive(art, nap.NIFVec3{X: rgba[0], Y: rgba[1], Z: rgba[2]}); err != nil {
		return m.fail(err)
	}
	root := m.tree.NewNode("")
	rootRef, err := m.tree.AVReference(root)
	if err != nil {
		return m.fail(err)
	}
	if err = m.constructorLocal.Set(rootRef); err != nil {
		return m.fail(err)
	}
	billboardTree, billboard, err := m.billboard.Borrow().Resolve()
	if err != nil {
		return m.fail(err)
	}
	if billboardTree != m.tree {
		return m.fail(errors.New("Sign Billboard moved outside its constructor namespace"))
	}
	if err = m.tree.Attach(root, billboard, false); err != nil {
		return m.fail(err)
	}
	if err = m.tree.Attach(billboard, art, false); err != nil {
		return m.fail(err)
	}

	if err = m.tree.Attach(marker, font, false); err != nil {
		return m.fail(err)
	}
	process, err := calls.assets.SourceTexturePolicyOwner()
	if err != nil {
		return m.fail(err)
	}
	m.depth, err = process.NewCurrentProperty("NiZBufferProperty")
	if err != nil {
		return m.fail(err)
	}
	if err = m.depth.MaskFlags(0xfffc, 0); err != nil {
		return m.fail(err)
	}
	if err = m.tree.AttachGeometryProperty(billboard, m.depth); err != nil {
		return m.fail(err)
	}
	if err = m.tree.PrepareUnitProperties(billboard); err != nil {
		return m.fail(err)
	}
	local, err = m.tree.Local(billboard)
	if err != nil {
		return m.fail(err)
	}
	local.Translation = [3]float32{0, 0, 5}
	if err = m.tree.SetLocal(billboard, local); err != nil {
		return m.fail(err)
	}
	if calls.plotPoint == nil {
		return m.fail(errors.New("Sign graph reached absent SDK plot point receiver"))
	}
	point, err := calls.plotPoint()
	if err != nil {
		return m.fail(err)
	}
	local, err = m.tree.Local(root)
	if err != nil {
		return m.fail(err)
	}
	local.Translation = point
	if err = m.tree.SetLocal(root, local); err != nil {
		return m.fail(err)
	}
	if calls.owner == -1 {
		if calls.globalFog == nil {
			return m.fail(errors.New("map sign: global sign has no fog provider"))
		}
		if err = calls.globalFog(rootRef); err != nil {
			return m.fail(err)
		}
	}
	m.assembled = true
	return nil
}

func (m *signModelRoot) bind(metadata *entityModelMetadata, call nap.CurrentModelMetadataCall) error {
	if m == nil {
		return errors.New("Sign model has no retained owner")
	}
	if m.failure != nil {
		return m.failure
	}
	if !m.assembled {
		return errors.New("Sign model has no completed graph prefix")
	}
	if err := bindEntityModel(m.tree, &m.owner, &m.argument, m.constructorLocal.Borrow(), true, metadata, call); err != nil {
		return m.fail(err)
	}
	return nil
}

func (m *signModelRoot) releaseConstructorLocals() error {
	if m == nil {
		return nil
	}
	if err := m.constructorLocal.Clear(); err != nil {
		return err
	}
	if m.asset != nil {
		if err := m.asset.ReleaseRoot(); err != nil {
			return err
		}
		m.asset = nil
	}
	return nil
}

func (m *signModelRoot) finishCallerLocals() error {
	if m == nil {
		return nil
	}
	if m.acquireCleanup != nil {
		if err := m.acquireCleanup.FinishCleanup(); err != nil {
			return err
		}
		m.acquireCleanup = nil
	}
	if err := m.argument.Clear(); err != nil {
		return err
	}
	return m.releaseConstructorLocals()
}

func (m *signModelRoot) releaseBillboard() error {
	if m == nil {
		return nil
	}
	return m.billboard.Clear()
}

func (m *signModelRoot) releaseModelOwner() error {
	if m == nil {
		return nil
	}
	return m.owner.Clear()
}

func (m *signModelRoot) borrowRoot() (int, error) {
	if m == nil {
		return -1, errors.New("Sign model has no physical owner")
	}
	return borrowEntityModelRoot(m.tree, &m.owner)
}
