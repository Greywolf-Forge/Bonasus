// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type currentPhysicalBoneLOD struct {
	state *currentBoneLODState[*plotCurrentAV, CurrentSkinSlot]

	loadStarted                                    bool
	loadPhase                                      uint8
	loadGroup, loadPair, loadCount, loadOuterCount uint32
	linkStarted                                    bool
	postStarted, postDone                          bool
	postRequest                                    int32
	nativeStarted, nativeDone                      bool

	clearPhase, freeCursor           uint8
	clearGroup, clearPair            int
	nodeFrees, innerFrees, pairFrees uint32
	tailCount                        uint32
	arraysFreed                      uint8
}

const (
	boneLODLoadClock uint8 = iota + 1
	boneLODLoadCurrent
	boneLODLoadNumLODs
	boneLODLoadNodeGroups
	boneLODLoadNodeCount
	boneLODLoadNodeRef
	boneLODLoadShapeGroups
	boneLODLoadPairCount
	boneLODLoadPairShape
	boneLODLoadPairSkin
	boneLODLoadTailCount
	boneLODLoadTailRef
	boneLODLoadComplete
)

func newCurrentPhysicalBoneLOD() *currentPhysicalBoneLOD {
	return &currentPhysicalBoneLOD{state: newCurrentBoneLOD[*plotCurrentAV, CurrentSkinSlot]()}
}

func (i *CurrentImport) updatePhysicalBoneLOD(id int) error {
	ref, err := i.ControllerReference(id)
	if err != nil {
		return err
	}
	c := ref.controller
	if c == nil || c.life.kind != "NiBoneLODController" || c.life.terminal || !c.loaded || !c.linked ||
		c.boneLOD == nil || c.boneLOD.state == nil || !c.boneLOD.postDone || c.boneLOD.clearPhase != 0 ||
		c.boneLOD.nativeStarted && !c.boneLOD.nativeDone {
		return unsupportedCurrent("CURRENT BoneLOD #%d Update requires completed Link and PostLink", id)
	}
	process := i.tree.effects
	if process == nil || process.next.Load() < 1 {
		return unsupportedCurrent("CURRENT BoneLOD #%d Update requires an initialized process", id)
	}
	override := process.ConstructionProfile().BoneLODOverride
	_, err = c.boneLOD.state.update(override, currentPhysicalBoneLODMemory())
	return err
}

func releasedBoneLODShape(node *plotCurrentAV) bool {
	return node != nil && node.effectLifetime != nil && node.effectLifetime.retired
}

func currentPhysicalBoneLODMemory() currentBoneLODMemory[*plotCurrentAV, CurrentSkinSlot] {
	return currentBoneLODMemory[*plotCurrentAV, CurrentSkinSlot]{
		flags: func(node *plotCurrentAV, clearMask, setMask uint16) error {
			if releasedBoneLODShape(node) {
				return nil
			}
			if err := (CurrentAVReference{node: node}).live(); err != nil {
				return err
			}
			if node.effectLifetime == nil || node.effectLifetime.terminal {
				return unsupportedCurrent("BoneLOD flags lack a live physical AV")
			}
			node.flags = node.flags&^clearMask | setMask
			return nil
		},
		assignPair: func(slot *CurrentSkinSlot, value CurrentSkinSlot) error {

			return slot.Set(CurrentSkinReference{state: value.state})
		},
		assignGeometry: func(node *plotCurrentAV, value CurrentSkinSlot) error {
			if releasedBoneLODShape(node) {
				return nil
			}
			return setCurrentGeometrySkin(node, value.state)
		},
	}
}

func (s *currentSourceStream) loadBoneLODController(r *kfReader, c *currentTimeController) (*KFController, *KFBoneLODController, error) {
	if c == nil || c.boneLOD == nil || c.life.kind != "NiBoneLODController" {
		return nil, nil, errors.New("SOURCE BoneLOD Load lost its typed factory")
	}
	b := c.boneLOD
	if b.loadStarted {
		return nil, nil, unsupportedCurrent("SOURCE BoneLOD Load prefix is cleanup-only; replay is not qualified")
	}
	b.loadStarted, b.loadPhase = true, boneLODLoadClock
	clock, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return clock, nil, err
	}
	*c.state = newInlineState(c.clock)
	wire := new(KFBoneLODController)
	b.state.source = wire
	b.loadPhase = boneLODLoadCurrent
	value := r.word()
	if r.err != nil {
		return clock, wire, r.err
	}
	wire.LOD, b.state.current = value, int16(value)
	b.loadPhase = boneLODLoadNumLODs
	value = r.word()
	if r.err != nil {
		return clock, wire, r.err
	}
	wire.NumLODs, b.state.numLODs = value, uint16(value)
	b.loadPhase = boneLODLoadNodeGroups
	b.loadOuterCount = r.word()
	if r.err != nil {
		return clock, wire, r.err
	}
	wire.NodeGroupCount = b.loadOuterCount
	if b.loadOuterCount > math.MaxUint16 {
		return clock, wire, unsupportedCurrent("BoneLOD outer group extent exceeds native WORD capacity")
	}
	for b.loadGroup = 0; b.loadGroup < b.loadOuterCount; b.loadGroup++ {
		g := int(b.loadGroup)
		b.state.nodes.slots = append(b.state.nodes.slots, make([]*plotCurrentAV, 0))
		b.state.nodes.size++
		wire.NodeGroups = append(wire.NodeGroups, make([]int32, 0))
		b.loadPhase = boneLODLoadNodeCount
		b.loadCount = r.word()
		if r.err != nil {
			return clock, wire, r.err
		}
		for b.loadPair = 0; b.loadPair < b.loadCount; b.loadPair++ {
			b.state.nodes.slots[g] = append(b.state.nodes.slots[g], nil)
			b.loadPhase = boneLODLoadNodeRef
			id := r.refRole(fmt.Sprintf("bone-group[%d][%d]", g, b.loadPair))
			if r.err != nil {
				return clock, wire, r.err
			}
			wire.NodeGroups[g] = append(wire.NodeGroups[g], id)
		}
	}
	b.loadPhase = boneLODLoadShapeGroups
	b.loadOuterCount = r.word()
	if r.err != nil {
		return clock, wire, r.err
	}
	if b.loadOuterCount > math.MaxUint16 {
		return clock, wire, unsupportedCurrent("BoneLOD outer group extent exceeds native WORD capacity")
	}
	for b.loadGroup = 0; b.loadGroup < b.loadOuterCount; b.loadGroup++ {
		g := int(b.loadGroup)
		b.state.shapes.slots = append(b.state.shapes.slots, make([]currentBoneLODPair[*plotCurrentAV, CurrentSkinSlot], 0))
		b.state.shapes.size++
		wire.ShapeGroups = append(wire.ShapeGroups, make([][2]int32, 0))
		b.loadPhase = boneLODLoadPairCount
		b.loadCount = r.word()
		if r.err != nil {
			return clock, wire, r.err
		}
		for b.loadPair = 0; b.loadPair < b.loadCount; b.loadPair++ {

			b.state.shapes.slots[g] = append(b.state.shapes.slots[g], currentBoneLODPair[*plotCurrentAV, CurrentSkinSlot]{})
			wire.ShapeGroups[g] = append(wire.ShapeGroups[g], [2]int32{-1, -1})
			p := &wire.ShapeGroups[g][b.loadPair]
			b.loadPhase = boneLODLoadPairShape
			id := r.refRole(fmt.Sprintf("shape-group[%d][%d].shape", g, b.loadPair))
			if r.err != nil {
				return clock, wire, r.err
			}
			p[0] = id
			b.loadPhase = boneLODLoadPairSkin
			id = r.refRole(fmt.Sprintf("shape-group[%d][%d].skin", g, b.loadPair))
			if r.err != nil {
				return clock, wire, r.err
			}
			p[1] = id
		}
	}
	b.loadPhase = boneLODLoadTailCount
	b.loadCount = r.word()
	if r.err != nil {
		return clock, wire, r.err
	}
	for b.loadPair = 0; b.loadPair < b.loadCount; b.loadPair++ {
		b.state.tail = append(b.state.tail, nil)
		b.tailCount++
		b.loadPhase = boneLODLoadTailRef
		id := r.refRole(fmt.Sprintf("shape[%d]", b.loadPair))
		if r.err != nil {
			return clock, wire, r.err
		}
		wire.Shapes = append(wire.Shapes, id)
	}
	b.loadPhase = boneLODLoadComplete
	return clock, wire, nil
}

func (s *currentSourceStream) linkBoneLOD(b *currentPhysicalBoneLOD) error {
	return b.state.link(func(id int32) (*plotCurrentAV, error) {
		if id == -1 {
			return nil, nil
		}
		if id < 0 || int(id) >= len(s.records) || s.records[id].av == nil {
			return nil, unsupportedCurrent("SOURCE BoneLOD AV link lacks its physical table entry")
		}
		return s.records[id].av, nil
	}, func(id int32) (CurrentSkinSlot, error) {
		if id == -1 {
			return CurrentSkinSlot{}, nil
		}
		if id < 0 || int(id) >= len(s.records) || s.records[id].skin == nil {
			return CurrentSkinSlot{}, unsupportedCurrent("SOURCE BoneLOD Skin link lacks its physical table entry")
		}
		return CurrentSkinSlot{state: s.records[id].skin}, nil
	}, currentPhysicalBoneLODMemory())
}

func (b *currentPhysicalBoneLOD) postLink() error {
	if b.clearPhase != 0 || b.postStarted {
		if b.postDone && b.clearPhase == 0 {
			return nil
		}
		return unsupportedCurrent("BoneLOD PostLink prefix is cleanup-only; replay is not qualified")
	}
	b.postStarted, b.postRequest = true, int32(b.state.current)
	b.state.current = -1
	_, err := b.state.set(b.postRequest, currentPhysicalBoneLODMemory())
	b.postDone = err == nil
	return err
}
