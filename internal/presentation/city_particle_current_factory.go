// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type CityCurrentEffectSource struct {
	Path  string
	Scale func() (float32, error)
}

type CityCurrentEffectPorts struct {
	Select       func() (CityCurrentEffectSource, error)
	Acquire      func(string, uint32) (*nap.CurrentAsset, error)
	CurrentGroup func() (nap.CurrentAVReference, error)
	UpdateGroup  func() error
}

func (g *CityParticleGroup) UseCurrentEffect(name string, p CityCurrentEffectPorts) error {
	if err := g.startCurrentCall("use"); err != nil {
		return err
	}
	call := g.currentCall
	var entry *cityParticleInstance
	for call.cursor != nil {
		if call.cursor.cacheName == name {
			entry = call.cursor
			break
		}
		call.cursor = g.next(call.cursor)
	}
	if entry == nil {

		entry = &cityParticleInstance{next: g.head, previous: g.head.previous, frame: &g.frame}
		call.cursor = entry
		if g.count >= 0x09249249 {
			return g.currentCallFailure(&nap.UnsupportedCurrent{Operation: "city effect cache count exceeds the supported range"})
		}
		g.publishEntry(entry)
	}
	entry.seen = true
	create := entry.currentRoot.IsNull()
	entry.cacheName = name
	if g.byName == nil {
		g.byName = make(map[string]*cityParticleInstance)
	}
	g.byName[name] = entry
	if !create {
		if entry.stopped {
			entry.stopped = false
			if err := setCurrentCityEmission(entry, true); err != nil {
				return g.currentCallFailure(err)
			}
		}
		g.currentCall = nil
		return nil
	}
	if p.Select == nil {
		return g.currentCallFailure(errors.New("City effect reached unavailable SDK selection"))
	}
	source, err := p.Select()
	if err != nil {
		return g.currentCallFailure(err)
	}
	if p.Acquire == nil {
		return g.currentCallFailure(errors.New("City effect reached unavailable canonical Acquire"))
	}
	call.acquired, err = p.Acquire(source.Path, 0x24)
	if err != nil {
		return g.currentCallFailure(err)
	}
	if call.acquired == nil || call.acquired.Origin == nil {
		return g.currentCallFailure(errors.New("City effect Acquire returned no physical import"))
	}
	root, err := call.acquired.RootReference()
	if err != nil {
		return g.currentCallFailure(err)
	}
	if root.IsNull() {
		return g.currentCallFailure(errors.New("City effect Acquire returned NULL before native Local scale"))
	}

	if err := call.local.Set(root); err != nil {
		return g.currentCallFailure(err)
	}
	if err := call.acquired.ReleaseRoot(); err != nil {
		return g.currentCallFailure(err)
	}
	tree, object, err := root.Resolve()
	if err != nil {
		return g.currentCallFailure(err)
	}
	local, err := tree.Local(object)
	if err != nil {
		return g.currentCallFailure(err)
	}
	capturedScale := local.Scale
	if source.Scale == nil {
		return g.currentCallFailure(errors.New("City effect reached unavailable borrowed EffectInfo scale"))
	}
	scale, err := source.Scale()
	if err != nil {
		return g.currentCallFailure(err)
	}

	value := float32(math.Abs(pc24.Mul(float64(scale), float64(capturedScale))))
	if err := root.StoreMeshUpdateLocalScale(value); err != nil {
		return g.currentCallFailure(err)
	}
	if p.CurrentGroup == nil {
		return g.currentCallFailure(errors.New("City effect reached unavailable owning group+84"))
	}
	group, err := p.CurrentGroup()
	if err != nil {
		return g.currentCallFailure(err)
	}
	groupTree, parent, err := group.Resolve()
	if err != nil {
		return g.currentCallFailure(err)
	}
	if call.acquired.Origin.Tree() != groupTree {

		if _, err := groupTree.AdoptCurrentOwned(call.acquired.Origin); err != nil {
			return g.currentCallFailure(err)
		}
	}
	tree, object, err = root.Resolve()
	if err != nil {
		return g.currentCallFailure(err)
	}
	if tree != groupTree {
		return g.currentCallFailure(errors.New("City effect transfer lost the actual root namespace"))
	}
	if err := groupTree.Attach(parent, object, true); err != nil {
		return g.currentCallFailure(err)
	}
	if p.UpdateGroup == nil {
		return g.currentCallFailure(errors.New("City effect reached unavailable group Update"))
	}
	if err := p.UpdateGroup(); err != nil {
		return g.currentCallFailure(err)
	}
	entry.currentRoot = root
	if err := call.local.Clear(); err != nil {
		return g.currentCallFailure(err)
	}

	if runtime := call.acquired.Origin.Runtime(); runtime != nil {
		var ok bool
		entry.ParticleInstance, ok = runtime.(*ParticleInstance)
		if !ok {
			return g.currentCallFailure(&nap.UnsupportedCurrent{Operation: "City effect reached a foreign canonical runtime"})
		}
	}
	call.acquired = nil
	if err := collectCurrentCitySystems(root, &entry.currentSystems); err != nil {
		return g.currentCallFailure(err)
	}
	if err := setCurrentCityEmission(entry, true); err != nil {
		return g.currentCallFailure(err)
	}
	g.currentCall = nil
	return nil
}

func collectCurrentCitySystems(ref nap.CurrentAVReference, out *[]nap.CurrentAVReference) error {
	tree, object, err := ref.Resolve()
	if err != nil {
		return err
	}
	if tree.IsNode(object) {
		for slot := 0; ; slot++ {
			count, err := tree.ChildSlotCount(object)
			if err != nil {
				return err
			}
			if slot >= count {
				break
			}
			child, err := tree.Child(object, slot)
			if err != nil {
				return err
			}
			if child < 0 {
				continue
			}
			childRef, err := tree.AVReference(child)
			if err != nil {
				return err
			}
			if err := collectCurrentCitySystems(childRef, out); err != nil {
				return err
			}
		}
	}
	particle, err := ref.IsParticleSystem()
	if err != nil {
		return err
	}
	if particle {
		*out = append(*out, ref)
	}
	return nil
}

func setCurrentCityEmission(entry *cityParticleInstance, active bool) error {
	for index := 0; index < len(entry.currentSystems); index++ {
		if _, err := entry.currentSystems[index].SetFirstEmitterControllerActive(active); err != nil {
			return err
		}
	}
	return nil
}
