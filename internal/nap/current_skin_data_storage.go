// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"math"
)

type currentSkinBoneStorage struct {
	bytes  uint32
	freed  bool
	values []NIFSkinBoneRaw
	states []currentSkinBoneState
}
type currentSkinWeightStorage struct {
	count      uint32
	floatKnown []uint8
	freed      bool
}
type currentSkinBoneState struct {
	transformKnown [13]uint8
	boundsKnown    [4]uint8
	weights        *currentSkinWeightStorage
}
type currentSkinBoneFrame struct {
	storage *currentSkinBoneStorage
	index   int
}

func currentSourceSkinDataHeader(d *currentSkinData) error {
	if d == nil || d.current == nil || d.current.kind != "NiSkinData" ||
		d.current.snapshot || d.current.terminal || d.current.retired {
		return unsupportedCurrent("SOURCE SkinData field requires its live physical receiver")
	}
	return nil
}
func (d *currentSkinData) sourceBoneCount() (uint32, error) {
	if err := currentSourceSkinDataHeader(d); err != nil {
		return 0, err
	}
	if !d.boneCountKnown {
		return 0, unsupportedCurrent("SOURCE SkinData count+40 is UNKNOWN")
	}
	return d.boneCount, nil
}

func (d *currentSkinData) allocateSourceBones() error {
	count := d.boneCount
	bytes := count * 0x4c
	if uint64(count)*0x4c > math.MaxUint32 {
		return unsupportedCurrent("SOURCE SkinData bone constructor reached unqualified wrapped DWORD allocation")
	}
	if d.bones != nil {
		return unsupportedCurrent("SOURCE SkinData Load replacement allocation is not qualified")
	}
	d.bones = &currentSkinBoneStorage{bytes: bytes}
	d.bonesAllocated = true
	return nil
}
func (d *currentSkinData) sourceBone(offset uint32) (currentSkinBoneFrame, error) {
	if err := currentSourceSkinDataHeader(d); err != nil {
		return currentSkinBoneFrame{}, err
	}
	b := d.bones
	if b == nil || b.freed || d.bonesFreed || offset%0x4c != 0 || uint64(offset)+0x4c > uint64(b.bytes) {
		return currentSkinBoneFrame{}, unsupportedCurrent("SOURCE SkinData bone address lacks its live physical allocation extent")
	}
	index := int(offset / 0x4c)

	for len(b.values) <= index {
		b.values = append(b.values, NIFSkinBoneRaw{})
		b.states = append(b.states, currentSkinBoneState{})
	}
	d.value.Bones, d.boneStates = b.values, b.states
	return currentSkinBoneFrame{b, index}, nil
}
func (b currentSkinBoneFrame) live() error {
	if b.storage == nil || b.storage.freed || b.index < 0 || b.index >= len(b.storage.values) || b.index >= len(b.storage.states) {
		return unsupportedCurrent("SOURCE SkinData reached a retired captured bone allocation")
	}
	return nil
}
func (b currentSkinBoneFrame) fields() (*NIFSkinBoneRaw, *currentSkinBoneState, error) {
	if err := b.live(); err != nil {
		return nil, nil, err
	}
	return &b.storage.values[b.index], &b.storage.states[b.index], nil
}
func (b currentSkinBoneFrame) transform() (*NIFTransformRaw, *[13]uint8, error) {
	value, state, err := b.fields()
	if err != nil {
		return nil, nil, err
	}
	return &value.Transform, &state.transformKnown, nil
}
func (b currentSkinBoneFrame) count() (uint16, error) {
	value, _, err := b.fields()
	if err != nil {
		return 0, err
	}
	return value.DeclaredWeightCount, nil
}
func (b currentSkinBoneFrame) weight(index uint32) (*NIFVertexWeightRaw, *currentSkinWeightStorage, error) {
	value, state, err := b.fields()
	if err != nil {
		return nil, nil, err
	}
	weights := state.weights
	if weights == nil || weights.freed || value.Weights == nil || index >= weights.count || uint64(index) >= uint64(len(value.Weights)) {
		return nil, nil, unsupportedCurrent("SOURCE SkinData weight address lacks its live physical allocation extent")
	}
	return &value.Weights[index], weights, nil
}

func currentSkinTransformFields(value *NIFTransformRaw) [13]*float32 {
	var fields [13]*float32
	for i := range value.Rotation {
		fields[i] = &value.Rotation[i]
	}
	fields[9], fields[10], fields[11], fields[12] = &value.Translation.X, &value.Translation.Y, &value.Translation.Z, &value.Scale
	return fields
}
func currentSkinBoundsFields(value *NIFBoundingSphere) [4]*float32 {
	return [4]*float32{&value.Center.X, &value.Center.Y, &value.Center.Z, &value.Radius}
}
func readCurrentSkinFloat(f *nifFields, value *float32, known *uint8) {
	f.sourceBytes(4, func(raw []byte) error {
		storeCurrentCompactFloat(value, raw)
		*known |= uint8((1 << len(raw)) - 1)
		return nil
	})
}
func readCurrentSkinWord(f *nifFields, value *uint16) {
	f.sourceBytes(2, func(raw []byte) error {
		var bytes [2]byte
		binary.LittleEndian.PutUint16(bytes[:], *value)
		copy(bytes[:], raw)
		*value = binary.LittleEndian.Uint16(bytes[:])
		return nil
	})
}
func readCurrentSkinTransform(f *nifFields, value *NIFTransformRaw, known *[13]uint8) {
	for i, field := range currentSkinTransformFields(value) {
		readCurrentSkinFloat(f, field, &known[i])
		if f.err != nil {
			return
		}
	}
}
