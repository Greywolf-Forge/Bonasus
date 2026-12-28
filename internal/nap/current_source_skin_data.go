// SPDX-License-Identifier: MIT
package nap

import "encoding/binary"

func (r *nifRecordReader) readCurrentSkinData(f *nifFields, d *currentSkinData) error {
	if err := currentSourceSkinDataHeader(d); err != nil {
		return err
	}
	readCurrentSkinTransform(f, &d.value.Transform, &d.transformKnown)
	f.sourceBytes(4, func(raw []byte) error {
		var bytes [4]byte
		binary.LittleEndian.PutUint32(bytes[:], d.boneCount)
		copy(bytes[:], raw)
		d.boneCount = binary.LittleEndian.Uint32(bytes[:])
		d.boneCountKnown = d.boneCountKnown || len(raw) == 4
		return nil
	})
	if f.err != nil {
		return f.err
	}
	if err := d.allocateSourceBones(); err != nil {
		return err
	}
	if r.version > 0x04000000 && r.version < 0x0a010065 {
		if value := f.ref("skin-partition"); f.err == nil {
			d.value.LegacyPartition = value
		}
	}
	hasWeights := true
	if r.version >= 0x0401000d {
		hasWeights = f.byte() != 0
	}
	if f.err != nil {
		return f.err
	}
	d.value.HasVertexWeights = hasWeights
	offset := uint32(0)
	for j := uint32(0); j < d.boneCount && f.err == nil; j++ {
		b, err := d.sourceBone(offset)
		if err != nil {
			return err
		}
		bone, state, err := b.fields()
		if err != nil {
			return err
		}
		readCurrentSkinTransform(f, &bone.Transform, &state.transformKnown)
		for i, field := range currentSkinBoundsFields(&bone.Bounds) {
			readCurrentSkinFloat(f, field, &state.boundsKnown[i])
		}
		readCurrentSkinWord(f, &bone.DeclaredWeightCount)
		if f.err != nil {
			break
		}
		if hasWeights {
			n := uint32(bone.DeclaredWeightCount)
			bone.Weights = make([]NIFVertexWeightRaw, int(n))
			state.weights = &currentSkinWeightStorage{count: n, floatKnown: make([]uint8, int(n))}

			for k := uint32(0); k < uint32(bone.DeclaredWeightCount) && f.err == nil; k++ {
				weight, allocation, err := b.weight(k)
				if err != nil {
					return err
				}
				readCurrentSkinWord(f, &weight.Vertex)
				readCurrentSkinFloat(f, &weight.Weight, &allocation.floatKnown[k])
			}
		}
		offset += 0x4c
	}
	if r.version == 0x04010009 && f.err == nil {
		_ = f.byte()
	}
	d.current.loaded = f.err == nil
	return f.err
}
