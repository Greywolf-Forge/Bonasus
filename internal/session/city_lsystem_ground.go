// SPDX-License-Identifier: MIT
package session

import (
	"container/list"
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type cityGroundInputs struct {
	world               lsystem.DefinitionTransform
	allow               func([]lsystem.AttributePayload) (bool, error)
	lookupBuildingScale func() error
	directory           func() (string, error)
	groundScale         func() (float32, error)
	plotPoint           func() ([2]float32, error)
	assets              *nap.CurrentAssets
	effects             *nap.EffectIssuer
	clock               *nap.InlineTimeCache
	particles           *presentation.ParticleProcess
}

type cityGroundCall struct {
	work      list.List
	instance  *lsystem.Instance
	model     nap.CurrentAVSlot
	acquired  *nap.CurrentAsset
	clone     *nap.CurrentImport
	property  nap.CurrentPropertyReference
	directory string
}

func (c *cityLSystemRuntime) materializeGround(in cityGroundInputs) error {
	if c == nil {
		return errors.New("City Ground lacks its physical LSystem")
	}
	if c.failure != nil {
		return c.failure
	}
	if !c.ready || c.terminalStarted || c.instances == nil || c.library == nil ||
		c.library.definition == nil || !c.graph.ready || c.groundEntered {
		return c.fail(errors.New("City Ground outside its reached generation"))
	}
	c.groundEntered = true
	frame := new(cityGroundCall)
	c.groundCall = frame

	if in.lookupBuildingScale == nil {
		return c.fail(errors.New("City Ground lacks its DetailManager caller"))
	}
	if err := in.lookupBuildingScale(); err != nil {
		return c.fail(err)
	}
	if in.directory == nil {
		return c.fail(errors.New("City Ground lacks its SDK MiscArt caller"))
	}
	var err error
	frame.directory, err = in.directory()
	if err != nil {
		return c.fail(err)
	}
	frame.work.PushBack(c.instances.Root)
	for frame.work.Len() != 0 {
		first := frame.work.Front()
		frame.instance = first.Value.(*lsystem.Instance)
		frame.work.Remove(first)
		i := frame.instance
		if i == nil || i.Owner != c.instances {
			return c.fail(errors.New("City Ground reached an absent or foreign root/child"))
		}
		if len(i.Children) == 0 {
			continue
		}
		applied, err := c.groundSubtreeApplied(i)
		if err != nil {
			return c.fail(err)
		}
		if !applied {
			continue
		}
		definition := c.library.definition
		if i.Definition < 0 || i.Definition >= len(definition.Bindings.Nodes) {
			return c.fail(errors.New("City Ground reached an invalid node definition"))
		}

		bindings := definition.Bindings.Nodes[i.Definition].Productions
		if i.ProductionIndex < 0 || int(i.ProductionIndex) >= len(bindings) {
			return c.fail(errors.New("City Ground reached an uninitialized production"))
		}
		production := bindings[i.ProductionIndex]
		if production < 0 || production >= len(definition.Productions) {
			return c.fail(errors.New("City Ground production binding is outside its definition"))
		}
		for _, art := range definition.Productions[production].Art {
			if in.allow == nil {
				return c.fail(errors.New("city ground has no builder"))
			}
			allowed, err := in.allow(art.Attributes)
			if err != nil {
				return c.fail(err)
			}
			if !allowed {
				continue
			}
			if art.Group != "decoration" {

				return c.fail(fmt.Errorf("no city ground presenter for method %q", art.Group))
			}
			if err := c.placeGroundDecoration(frame, in, art); err != nil {
				return c.fail(err)
			}
		}

		for _, child := range i.Children {
			frame.work.PushBack(child)
		}
	}
	frame.instance = nil
	frame.directory = ""
	c.groundCall = nil
	return nil
}

func (c *cityLSystemRuntime) groundSubtreeApplied(i *lsystem.Instance) (bool, error) {
	if i == nil || i.Owner != c.instances {
		return false, errors.New("City Ground subtree has no actual instance")
	}
	if i.Applied {
		return true, nil
	}
	for _, child := range i.Children {
		applied, err := c.groundSubtreeApplied(child)
		if err != nil || applied {
			return applied, err
		}
	}
	return false, nil
}

func (c *cityLSystemRuntime) acquireGroundModel(frame *cityGroundCall, in cityGroundInputs, target string) error {
	if in.assets == nil {
		return errors.New("City Ground lacks the actual CurrentAssets owner")
	}
	if !frame.model.Borrow().IsNull() || frame.acquired != nil || frame.clone != nil {
		return errors.New("City Ground reached a model with unfinished locals")
	}
	file, name, named := strings.Cut(frame.directory+target, "::")
	flags := uint32(0x24)
	if named {
		flags = 0x28
	} else {
		present, err := in.assets.SourceFileExists(file)
		if err != nil {
			return err
		}
		if !present {
			return fmt.Errorf("cannot report missing city ground file %q", file)
		}
	}
	var err error
	frame.acquired, err = in.assets.Acquire(file, flags)
	if err != nil {
		return err
	}
	ref, err := frame.acquired.RootReference()
	if err != nil {
		return err
	}
	if err := frame.model.Set(ref); err != nil {
		return err
	}

	origin := frame.acquired.Origin
	if err := frame.acquired.ReleaseRoot(); err != nil {
		return err
	}
	frame.acquired = nil
	if !named {
		frame.clone = origin
		return nil
	}
	selected, err := frame.model.Borrow().FindPlotObject(name)
	if err != nil {
		return err
	}
	if selected.IsNull() {
		return fmt.Errorf("cannot report missing city ground node %q", name)
	}
	tree, object, err := selected.Resolve()
	if err != nil {
		return err
	}
	if !tree.IsNode(object) {
		return fmt.Errorf("cannot report invalid city ground node type %q", name)
	}
	var cloneRef nap.CurrentAVReference
	if origin.Runtime() == nil {
		frame.clone, err = origin.NativeClone(object, in.clock, nil)
		if err == nil {
			cloneRef, err = frame.clone.RootReference()
		}
	} else if _, ok := origin.Runtime().(*presentation.ParticleInstance); ok {
		frame.clone, cloneRef, err = presentation.NativeCloneSelectedParticleMesh(selected, in.particles)
	} else {
		return fmt.Errorf("City Ground native clone reached unsupported runtime %T", origin.Runtime())
	}
	if err != nil {
		return err
	}
	if err := frame.model.Set(cloneRef); err != nil {
		return err
	}

	if err := frame.model.Borrow().Update(0, true); err != nil {
		return err
	}
	for axis := 0; axis < 3; axis++ {
		if err := frame.model.Borrow().StoreMeshUpdateLocalTranslation(axis, 0); err != nil {
			return err
		}
	}
	return frame.model.Borrow().Update(0, false)
}
