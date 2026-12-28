// SPDX-License-Identifier: MIT
package nap

import "errors"

func nativeCurrentSkin(source *currentSkinState, sourceTree *CurrentTree, target *CurrentImport, objects map[int]int, register ...func(*currentSkinState)) (*currentSkinState, bool, error) {
	if source == nil {
		return nil, false, errors.New("native Skin lacks its source allocation")
	}
	if source.current != nil && (source.current.snapshot || source.current.terminal) {
		return nil, false, unsupportedCurrent("native Skin copy requires a live physical source")
	}
	if source.data == nil || len(source.bones) != len(source.data.value.Bones) {
		return nil, false, unsupportedCurrent("native Skin requires matched Data and raw bone slots")
	}
	remap := func(ref currentSkinAVRef) (currentSkinAVRef, bool, error) {
		if ref.origin == nil {
			return ref, false, nil
		}
		id, err := ref.object()
		if err != nil {
			return currentSkinAVRef{}, false, err
		}

		if ref.origin.tree != sourceTree {
			return ref, false, nil
		}
		mapped, exists := objects[id]
		if !exists {
			return ref, false, nil
		}
		node := target.tree.nodes[mapped]
		return currentSkinAVRef{origin: target, occurrence: node.occurrence}, true, nil
	}
	root, hit, err := remap(source.root)
	if err != nil {
		return nil, false, err
	}
	bones := make([]currentSkinAVRef, len(source.bones))
	for index, ref := range source.bones {
		var mapped bool
		bones[index], mapped, err = remap(ref)
		if err != nil {
			return nil, false, err
		}
		hit = hit || mapped
	}
	if !hit {
		return source, false, nil
	}
	copy := newCurrentSkin(source.identity.record)
	copy.identity.source = source.identity.source
	copy.source = source.source
	if source.current != nil {
		copy.current = &currentSkinLifetime{kind: "NiSkinInstance", issuer: source.current.issuer, loaded: true}
	}

	for _, remember := range register {
		remember(copy)
	}
	if source.current != nil {
		if err := setCurrentSkinData(&copy.data, &copy.dataPendingRetain, source.data); err != nil {
			return copy, true, err
		}
		if err := setCurrentSkinPartition(&copy.partition, &copy.partitionPendingRetain, source.partition); err != nil {
			return copy, true, err
		}
		copy.boneRefCount, copy.boneRefCountKnown, copy.bonesAllocated = uint32(len(bones)), true, true
	} else {
		copy.data, copy.partition = source.data, source.partition
	}
	copy.root, copy.bones, copy.linked = root, bones, true
	return copy, true, nil
}

type nativeSkinCopy struct {
	source, target *CurrentImport
	objects        map[int]int
	copied         map[*CurrentSkinInstance]*currentSkinState
	reached        map[*CurrentSkinInstance]*CurrentSkinInstance
}

func newNativeSkinCopy(source, target *CurrentImport, objects map[int]int) *nativeSkinCopy {
	target.skinRecords = make(map[int]*CurrentSkinInstance)
	return &nativeSkinCopy{source: source, target: target, objects: objects, copied: make(map[*CurrentSkinInstance]*currentSkinState), reached: make(map[*CurrentSkinInstance]*CurrentSkinInstance)}
}
func (c *nativeSkinCopy) processOne(oldID int) error {
	newID, exists := c.objects[oldID]
	if !exists {
		return errors.New("native Skin process lacks its constructed AV")
	}
	source, target := c.source, c.target
	old, next := source.tree.nodes[oldID], target.tree.nodes[newID]
	if old.skin == nil {
		return nil
	}
	if old.geometry == nil || next.geometry == nil {
		if old.shape == nil || next.shape == nil || next.skinSlot == nil {
			return errors.New("native Skin source has no physical Geometry slot")
		}
	}
	state, err := source.tree.currentSkin(old.skin)
	if err != nil {
		return err
	}
	clone := c.copied[old.skin]
	if clone == nil {
		clone, _, err = nativeCurrentSkin(state, source.tree, target, c.objects, func(copy *currentSkinState) {
			c.copied[old.skin] = copy
			if target.tree.skins == nil {
				target.tree.skins = make(map[*CurrentSkinInstance]*currentSkinState)
			}
			target.tree.skins[copy.identity] = copy
		})
		if err != nil {
			return err
		}
	}
	if clone.current != nil {
		if target.tree.skins == nil {
			target.tree.skins = make(map[*CurrentSkinInstance]*currentSkinState)
		}
		target.tree.skins[clone.identity] = clone
		if err := setCurrentGeometrySkin(next, clone); err != nil {
			return err
		}
	} else {
		target.tree.linkGeometrySkin(next, clone)
	}
	c.reached[old.skin] = clone.identity
	return nil
}
func (c *nativeSkinCopy) finish() {
	for record, handle := range c.source.skinRecords {
		if clone := c.reached[handle]; clone != nil {
			c.target.skinRecords[record] = clone
		}
	}
}
func (target *CurrentImport) cloneNativeSkins(source *CurrentImport, root int, objects map[int]int) error {
	context := newNativeSkinCopy(source, target, objects)
	var process func(int) error
	process = func(oldID int) error {
		if err := context.processOne(oldID); err != nil {
			return err
		}
		for _, child := range source.tree.nodes[oldID].children {
			if child >= 0 {
				if err := process(child); err != nil {
					return err
				}
			}
		}
		owned, err := source.nativeOwnedAVs(oldID)
		if err != nil {
			return err
		}
		for _, child := range owned {
			if err := process(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := process(root); err != nil {
		return err
	}
	context.finish()
	return nil
}
