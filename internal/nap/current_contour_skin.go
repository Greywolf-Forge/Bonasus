// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

type currentContourSkinFrame struct {
	cause     error
	geometry  *plotCurrentAV
	bones     []currentSkinAVRef
	root      currentSkinAVRef
	boneCount uint32
	rawSkin   *currentSkinState
	skin      *currentSkinState
	builder   *currentSkinPartitionBuild
}

func (f *currentContourSkinFrame) Error() string {
	return fmt.Sprintf("physical contour Skin construction pending: %v", f.cause)
}
func (f *currentContourSkinFrame) Unwrap() error { return f.cause }
func (f *currentContourSkinFrame) stop(err error) error {
	f.cause = err
	return f
}

func (f *currentContourSkinFrame) ResumeConstructor() error {
	if f == nil || f.rawSkin == nil || f.rawSkin.cache != nil {
		return nil
	}
	skin := f.rawSkin
	if skin.current == nil || skin.current.snapshot || skin.current.terminal ||
		skin.current.references != 0 || skin.data == nil || !skin.dataPendingRetain {
		return f.stop(unsupportedCurrent("contour skin lost its retained geometry during resume"))
	}
	if err := setCurrentSkinData(&skin.data, &skin.dataPendingRetain, skin.data); err != nil {
		return f.stop(err)
	}
	f.finishConstructorFields()
	return nil
}

func (f *currentContourSkinFrame) finishConstructorFields() {
	skin := f.rawSkin
	skin.cache = &currentSkinCache{stamp: math.MaxUint32}
	skin.root, skin.bones = f.root, f.bones
	skin.boneRefCount, skin.boneRefCountKnown, skin.bonesAllocated = f.boneCount, true, true
	skin.linked = true
	f.bones = nil
}

func startRawSkinTerminal(l *currentSkinLifetime, kind string) error {
	if l == nil || l.snapshot || l.kind != kind || l.references != 0 {
		return unsupportedCurrent("raw %s cleanup lost its unadopted physical allocation", kind)
	}
	if !l.terminal {
		l.terminal = true
		l.rendererTerminal.Store(true)
	}
	return nil
}

func (f *currentContourSkinFrame) FinishCleanup() error {
	if f == nil {
		return nil
	}
	if f.builder != nil {
		p := f.builder.partition
		if p != nil && f.skin != nil && f.skin.partition == p {
			if f.skin.partitionPendingRetain {
				if err := setCurrentSkinPartition(&f.skin.partition, &f.skin.partitionPendingRetain, p); err != nil {
					return f.stop(err)
				}
			}

			f.builder.partition = nil
		}
		if err := f.builder.finishCleanup(); err != nil {
			return f.stop(err)
		}
		f.builder = nil
	}
	if f.rawSkin != nil {
		skin := f.rawSkin
		if f.geometry.geometry.skin == skin {
			if f.geometry.geometry.skinPendingRetain {
				if err := setCurrentGeometrySkin(f.geometry, skin); err != nil {
					return f.stop(err)
				}
			}
			f.rawSkin = nil
		} else {
			if skin.cache == nil {

				return f.stop(unsupportedCurrent("unfinished contour skin must resume construction on its own instance before cleanup"))
			}
			if skin.dataPendingRetain {
				if err := setCurrentSkinData(&skin.data, &skin.dataPendingRetain, skin.data); err != nil {
					return f.stop(err)
				}
			}
			if skin.partitionPendingRetain {
				if err := setCurrentSkinPartition(&skin.partition, &skin.partitionPendingRetain, skin.partition); err != nil {
					return f.stop(err)
				}
			}
			if err := startRawSkinTerminal(skin.current, "NiSkinInstance"); err != nil {
				return f.stop(err)
			}
			if err := skin.release(); err != nil {
				return f.stop(err)
			}
			f.rawSkin = nil
		}
	}
	f.bones = nil
	return nil
}

func (s *CurrentTree) copyPhysicalContourSkin(node *plotCurrentAV, source *currentSkinState) error {
	f := &currentContourSkinFrame{geometry: node}
	if source == nil || source.current == nil || source.current.snapshot || source.current.terminal {
		return f.stop(unsupportedCurrent("contour Skin copy lacks the reached live B8"))
	}
	data := source.data
	if data == nil || data.current == nil || data.current.snapshot || data.current.terminal || !data.boneCountKnown {
		return f.stop(unsupportedCurrent("contour Skin copy cannot read physical SkinData+40"))
	}
	f.bones = make([]currentSkinAVRef, int(data.boneCount))
	for j := range f.bones {
		if source.bonesFreed || j >= len(source.bones) {
			return f.stop(unsupportedCurrent("contour Skin copy reached missing raw bone pointer %d", j))
		}
		f.bones[j] = source.bones[j]
	}

	fresh := &currentSkinState{
		current:  &currentSkinLifetime{kind: "NiSkinInstance", issuer: node.geometry.issuer},
		identity: &CurrentSkinInstance{record: -1},
		source:   NIFSkinInstanceRaw{RecordIndex: math.MaxUint32, Data: -1, Partition: -1, SkeletonRoot: -1},
	}
	f.rawSkin, f.skin = fresh, fresh
	f.root, f.boneCount = source.root, data.boneCount
	if err := setCurrentSkinData(&fresh.data, &fresh.dataPendingRetain, data); err != nil {
		return f.stop(err)
	}
	f.finishConstructorFields()

	if err := setCurrentGeometrySkin(node, fresh); err != nil {
		return f.stop(err)
	}
	f.rawSkin = nil
	s.linkGeometrySkin(node, fresh)

	if node.shader != nil || node.controller != nil || len(node.extras.slots) != 0 {
		return f.stop(unsupportedCurrent("contour Skin prepare lost its fresh Geometry constructor profile"))
	}
	p := &currentSkinPartition{
		current:   &currentSkinLifetime{kind: "NiSkinPartition", issuer: node.geometry.issuer},
		resources: &currentSkinPartitionResources{},
		value:     NIFSkinPartitionRaw{RecordIndex: math.MaxUint32},
	}
	f.builder = &currentSkinPartitionBuild{partition: p}
	if _, err := f.builder.build(node.geometry.data, data, 4, 4, true); err != nil {
		return f.stop(err)
	}

	if err := setCurrentSkinPartition(&fresh.partition, &fresh.partitionPendingRetain, p); err != nil {
		return f.stop(err)
	}
	f.builder.partition = nil
	f.builder.freeTemporaries()

	return nil
}
