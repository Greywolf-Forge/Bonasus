// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type ordinaryEffectKFMConstruction struct {
	assets              *nap.CurrentAssets
	index               *animationAssociations
	pageMax             func() (int32, error)
	setDefaultPageMax   func(int32)
	body                func(*nap.CurrentActor) (nap.CurrentAVReference, error)
	initializeCallbacks func() error
	bindCalls           func(*ordinaryEffectAnimation) presentation.UnitPathServices
	incarnation         uint32
	observation         *EffectKFMObservation
}

func (m *ordinaryEffectModel) loadKFM(path string, c ordinaryEffectKFMConstruction) error {
	if m == nil || m.animation != nil {
		return errors.New("effect: model must be pending before KFM setup")
	}
	a := &ordinaryEffectAnimation{index: c.index, incarnation: c.incarnation}
	m.animation = a
	if c.assets == nil {
		return errors.New("effect: no active asset manager")
	}
	var err error
	a.kfmOutput, err = c.assets.AcquireKFM(path, 8)
	if err != nil {
		return err
	}
	if a.kfmOutput == nil {
		return errors.New("effect: cannot read a null KFM")
	}
	tool := a.kfmOutput.BorrowKFM()
	if c.observation != nil {
		c.observation.SHA256 = a.kfmOutput.Reference.SHA256
	}
	if err = a.kfmOutput.ReleaseRoot(); err != nil {
		return err
	}
	a.kfmOutput = nil
	directory, err := nap.CurrentActorSourceDirectory(path)
	if err != nil {
		return err
	}
	var absent *nap.CurrentImport
	a.actorOutput, _, err = absent.BindCurrentKFMReference(tool, directory)
	if err != nil {
		return err
	}
	if c.pageMax == nil {
		return errors.New("effect: page limit is unavailable")
	}
	pageMax, err := c.pageMax()
	if err != nil {
		return err
	}
	wrapper, err := presentation.NewCurrentAnimationWrapper(a.actorOutput, c.assets, pageMax)
	if err != nil {
		return err
	}
	a.constructingWrapper = wrapper
	a.actorOutput = nil
	base, _, err := tool.BasePath()
	if err != nil {
		return err
	}
	model, _, err := tool.ModelName()
	if err != nil {
		return err
	}
	cString := func(v string) string {
		if at := strings.IndexByte(v, 0); at >= 0 {
			return v[:at]
		}
		return v
	}
	name := cString(base) + cString(model)
	if c.observation != nil {
		c.observation.Model = name
	}
	a.bodyOutput, err = c.assets.Acquire(name, 0x24)
	if err != nil {
		return err
	}
	body := a.bodyOutput
	var origin *nap.CurrentImport
	root := -1
	if body != nil {
		origin = body.Origin
		if origin == nil {
			return errors.New("effect: body has no imported scene")
		}
		root = origin.Root()
	}

	bound, err := wrapper.Actor().RebindBody(origin, root)
	if err != nil {
		return err
	}
	if c.observation != nil {
		c.observation.Rebound = &bound
	}
	if body != nil {
		if err = body.ReleaseRoot(); err != nil {
			return err
		}
	}
	a.bodyOutput = nil

	a.wrapper, a.constructingWrapper = wrapper, nil
	if err = a.bindContext(m); err != nil {
		return err
	}
	if c.body == nil {
		return &nap.UnsupportedCurrent{Operation: "effect: actor root is unavailable"}
	}
	ref, err := c.body(wrapper.Actor())
	if err != nil {
		return err
	}
	var tree *nap.CurrentTree
	modelRoot := -1
	if !ref.IsNull() {
		tree, modelRoot, err = ref.Resolve()
		if err != nil {
			return err
		}
		if !tree.IsNode(modelRoot) {
			ref = nap.CurrentAVReference{}
			tree = nil
			modelRoot = -1
		}
	}

	if err = m.rootOwner.Set(ref); err != nil {
		return err
	}
	if modelRoot >= 0 {

		m.tree, m.root = tree, modelRoot
		if body == nil || origin == nil {
			return errors.New("ordinary Actor body lost its reached source provenance")
		}
		m.origin, m.asset = origin, body
		if origin.Tree() != tree {
			return errors.New("ordinary Actor body changed its physical import namespace")
		}
	}
	if c.initializeCallbacks == nil {
		return errors.New("effect: actor callback is missing")
	}
	if err = c.initializeCallbacks(); err != nil {
		return err
	}
	wrapper.SetRegisterText(true)
	if c.setDefaultPageMax == nil {
		return errors.New("effect: default page limit cannot be set")
	}
	c.setDefaultPageMax(2)
	if c.bindCalls == nil {
		return errors.New("ordinary context lacks its actual path services")
	}
	a.calls = c.bindCalls(a)
	return nil
}
