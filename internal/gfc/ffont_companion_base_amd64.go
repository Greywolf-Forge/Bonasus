// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/nap"
)

type ffontCompanionBase struct {
	ffontNameReceiver
	process                    *ffontProcess
	strings                    *fstring.Owner
	string120                  *fstring.Slot
	dimensions                 ffontCompanionDimensions
	zero10C                    uint32
	identifierD0, identifierD8 int32
	flagsD4                    [4]byte
	zeroDC, zeroF8, zero108    uint32
	originE8, originFC         nap.NIFVec3
	scale11C                   float32
	indices128                 [20]int32
	helper124                  any
	helperKnown                bool
	model178                   nap.CurrentAVSlot

	initEntered, initialized bool
	initPlatformCleanup      bool
	initPhase                string
	initStopped              error
	nameCall                 *ffontNameCall
	constructorName          *ffontBaseNameArgument
	closeCall                *ffontCompanionBaseCloseCall
	detachCall               *ffontCompanionDetachCall
	destroyed                bool
}

func (b *ffontCompanionBase) stopInitialize(err error) error {
	b.initStopped = fmt.Errorf("FFont base %s: %w", b.initPhase, err)
	return b.initStopped
}

func (b *ffontCompanionBase) initialize(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource) error {
	return b.initializeWithName(tree, process, renderer, nil)
}

func (b *ffontCompanionBase) initializeWithName(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource, name *ffontBaseNameArgument) error {
	if b == nil {
		return errors.New("FFont base receiver is absent")
	}
	if b.initEntered {
		if b.initPlatformCleanup {

			if err := b.nameCall.run(); err != nil {
				return err
			}
			b.initPlatformCleanup = false
			return b.finishInitialization()
		}
		if b.initStopped != nil {
			return b.initStopped
		}
		return errors.New("FFont base constructor was already entered")
	}
	if tree == nil || process == nil || process.issuer == nil {
		return errors.New("FFont base has no actual tree/process binding")
	}
	if err := tree.RequireProcess(process.issuer); err != nil {
		return err
	}
	b.initEntered = true
	b.constructorName = name
	b.process = process
	b.initPhase = "font node: initialize node"
	object := tree.NewNodeWithCapacity("", 0)
	var err error
	b.av, err = tree.AVReference(object)
	if err != nil {
		return b.stopInitialize(err)
	}

	b.zero10C = 0
	b.dimensions.width, b.dimensions.zero114, b.dimensions.height = 0, 0, 0
	b.initPhase = "font node: set initial string"
	b.strings, err = process.requireStrings()
	if err != nil {
		return b.stopInitialize(err)
	}
	b.string120, err = b.strings.NewSlot()
	if err != nil {
		return b.stopInitialize(err)
	}
	b.model178 = nap.CurrentAVSlot{}

	b.identifierD0 = -1
	b.flagsD4 = [4]byte{}
	b.zeroDC = 0
	b.manager = nil
	b.managerKnown = true
	b.zero10C = 0
	b.initPhase = "font node: query onscreen dimensions"
	if err := b.dimensions.initialize(process, renderer); err != nil {
		return b.stopInitialize(err)
	}
	b.initPhase = "font node: read horizontal origin"
	b.originE8 = process.issuer.ConstructionProfile().AVOrigin
	b.zeroF8 = 0
	b.zero108 = 0
	b.initPhase = "font node: read vertical origin"
	b.originFC = process.issuer.ConstructionProfile().AVOrigin
	b.scale11C = 1
	for i := range b.indices128 {
		b.indices128[i] = -1
	}
	b.identifierD8 = -1
	b.helper124 = nil
	b.helperKnown = true
	if err := b.initializeName(); err != nil {
		if b.initPlatformCleanup {
			return err
		}
		return b.stopInitialize(err)
	}
	return b.finishInitialization()
}

func (b *ffontCompanionBase) finishInitialization() error {

	b.initPhase = "font node: set local translation"
	if err := storeFFontCompanionPosition(b.av, [3]float32{}); err != nil {
		return b.stopInitialize(err)
	}
	b.initPhase = "font node: refresh properties"
	tree, object, err := b.av.Resolve()
	if err != nil {
		return b.stopInitialize(err)
	}
	if err := tree.PrepareUnitProperties(object); err != nil {
		return b.stopInitialize(err)
	}
	b.initPhase = "font node: refresh effects"
	tree, object, err = b.av.Resolve()
	if err != nil {
		return b.stopInitialize(err)
	}
	if err := tree.RefreshLightScopes(object); err != nil {
		return b.stopInitialize(err)
	}
	b.initPhase = "font node: update node"
	if err := b.av.Update(0, true); err != nil {
		return b.stopInitialize(err)
	}

	b.initPhase = "base returned"
	b.initialized = true
	return nil
}
