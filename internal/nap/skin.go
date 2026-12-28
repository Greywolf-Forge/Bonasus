// SPDX-License-Identifier: MIT

package nap

import "fmt"

type NIFMatrix3Raw [9]float32

type NIFTransformRaw struct {
	Rotation    NIFMatrix3Raw
	Translation NIFVec3
	Scale       float32
}

type NIFSkinInstanceRaw struct {
	RecordIndex  uint32
	Data         int32
	Partition    int32
	SkeletonRoot int32
	Bones        []int32
}

type NIFVertexWeightRaw struct {
	Vertex uint16
	Weight float32
}

type NIFSkinBoneRaw struct {
	Transform           NIFTransformRaw
	Bounds              NIFBoundingSphere
	DeclaredWeightCount uint16
	Weights             []NIFVertexWeightRaw
}

type NIFSkinDataRaw struct {
	LegacyPartition  int32
	RecordIndex      uint32
	Transform        NIFTransformRaw
	HasVertexWeights bool
	Bones            []NIFSkinBoneRaw
}

type NIFSkinPartitionBlockRaw struct {
	NumVertices    uint16
	NumTriangles   uint16
	NumBones       uint16
	NumStrips      uint16
	BonesPerVertex uint16

	Bones          []uint16
	HasVertexMap   bool
	VertexMap      []uint16
	HasWeights     bool
	Weights        []float32
	StripLengths   []uint16
	HasTriangles   bool
	Strips         [][]uint16
	Triangles      []uint16
	HasBoneIndices bool
	BoneIndices    []uint8
}

type NIFSkinPartitionRaw struct {
	RecordIndex uint32
	Partitions  []NIFSkinPartitionBlockRaw
}

func DecodeNIFSkinInstanceRaw(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
) (NIFSkinInstanceRaw, error) {
	cursor, err := nifGeometryRecordCursor(data, header, record, "NiSkinInstance")
	if err != nil {
		return NIFSkinInstanceRaw{}, err
	}
	raw := NIFSkinInstanceRaw{
		RecordIndex:  record.Index,
		Data:         -1,
		Partition:    -1,
		SkeletonRoot: -1,
	}
	if raw.Data, err = readNIFRecordReference(&cursor, header, "skin-data"); err != nil {
		return NIFSkinInstanceRaw{}, err
	}
	if header.VersionCode >= 0x0a010065 {
		if raw.Partition, err = readNIFRecordReference(&cursor, header, "skin-partition"); err != nil {
			return NIFSkinInstanceRaw{}, err
		}
	}
	if raw.SkeletonRoot, err = readNIFRecordReference(&cursor, header, "skeleton-root"); err != nil {
		return NIFSkinInstanceRaw{}, err
	}
	count, err := cursor.u32()
	if err != nil {
		return NIFSkinInstanceRaw{}, fmt.Errorf("skin bone ref count: %w", err)
	}
	if uint64(count)*4 > uint64(cursor.remaining()) {
		return NIFSkinInstanceRaw{}, fmt.Errorf("NIF count %d exceeds remaining bytes", count)
	}
	raw.Bones = make([]int32, int(count))
	for index := range raw.Bones {
		raw.Bones[index], err = readNIFRecordReference(
			&cursor,
			header,
			fmt.Sprintf("skin-bone[%d]", index),
		)
		if err != nil {
			return NIFSkinInstanceRaw{}, err
		}
	}
	if cursor.remaining() != 0 {
		return NIFSkinInstanceRaw{}, fmt.Errorf(
			"NiSkinInstance record %d left %d unconsumed bytes",
			record.Index,
			cursor.remaining(),
		)
	}
	return raw, nil
}

func DecodeNIFSkinDataRaw(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
) (NIFSkinDataRaw, error) {
	cursor, err := nifGeometryRecordCursor(data, header, record, "NiSkinData")
	if err != nil {
		return NIFSkinDataRaw{}, err
	}
	raw := NIFSkinDataRaw{RecordIndex: record.Index, LegacyPartition: -1}
	if raw.Transform, err = readNIFTransformRaw(&cursor); err != nil {
		return NIFSkinDataRaw{}, fmt.Errorf("skin transform: %w", err)
	}
	boneCount, err := cursor.u32()
	if err != nil {
		return NIFSkinDataRaw{}, fmt.Errorf("skin bone count: %w", err)
	}
	if uint64(boneCount)*70 > uint64(cursor.remaining()) {
		return NIFSkinDataRaw{}, fmt.Errorf("NIF count %d exceeds remaining bytes", boneCount)
	}
	if header.VersionCode <= 0x0a010000 {
		if raw.LegacyPartition, err = readNIFRecordReference(&cursor, header, "skin-partition"); err != nil {
			return raw, err
		}
	}
	if raw.HasVertexWeights, err = readNIFFlag(&cursor, "skin vertex weights present"); err != nil {
		return NIFSkinDataRaw{}, err
	}
	raw.Bones = make([]NIFSkinBoneRaw, int(boneCount))
	for boneIndex := range raw.Bones {
		bone := &raw.Bones[boneIndex]
		if bone.Transform, err = readNIFTransformRaw(&cursor); err != nil {
			return NIFSkinDataRaw{}, fmt.Errorf("skin bone %d transform: %w", boneIndex, err)
		}
		if bone.Bounds.Center, err = readNIFVec3(&cursor); err != nil {
			return NIFSkinDataRaw{}, fmt.Errorf("skin bone %d bounds center: %w", boneIndex, err)
		}
		if bone.Bounds.Radius, err = readNIFFloat32(&cursor); err != nil {
			return NIFSkinDataRaw{}, fmt.Errorf("skin bone %d bounds radius: %w", boneIndex, err)
		}
		if bone.DeclaredWeightCount, err = cursor.u16(); err != nil {
			return NIFSkinDataRaw{}, fmt.Errorf("skin bone %d weight count: %w", boneIndex, err)
		}
		if !raw.HasVertexWeights {
			continue
		}
		if int(bone.DeclaredWeightCount)*6 > cursor.remaining() {
			return NIFSkinDataRaw{}, fmt.Errorf("truncated skin bone weights")
		}
		bone.Weights = make([]NIFVertexWeightRaw, int(bone.DeclaredWeightCount))
		for weightIndex := range bone.Weights {
			if bone.Weights[weightIndex].Vertex, err = cursor.u16(); err != nil {
				return NIFSkinDataRaw{}, fmt.Errorf(
					"skin bone %d weight %d vertex: %w",
					boneIndex,
					weightIndex,
					err,
				)
			}
			if bone.Weights[weightIndex].Weight, err = readNIFFloat32(&cursor); err != nil {
				return NIFSkinDataRaw{}, fmt.Errorf(
					"skin bone %d weight %d value: %w",
					boneIndex,
					weightIndex,
					err,
				)
			}
		}
	}
	if cursor.remaining() != 0 {
		return NIFSkinDataRaw{}, fmt.Errorf(
			"NiSkinData record %d left %d unconsumed bytes",
			record.Index,
			cursor.remaining(),
		)
	}
	return raw, nil
}

func DecodeNIFSkinPartitionRaw(
	data []byte,
	header NIFContainerHeader,
	record NIFRecordRange,
) (NIFSkinPartitionRaw, error) {
	cursor, err := nifGeometryRecordCursor(data, header, record, "NiSkinPartition")
	if err != nil {
		return NIFSkinPartitionRaw{}, err
	}
	count, err := cursor.u32()
	if err != nil {
		return NIFSkinPartitionRaw{}, fmt.Errorf("skin partition count: %w", err)
	}
	if uint64(count)*10 > uint64(cursor.remaining()) {
		return NIFSkinPartitionRaw{}, fmt.Errorf("NIF count %d exceeds remaining bytes", count)
	}
	raw := NIFSkinPartitionRaw{
		RecordIndex: record.Index,
		Partitions:  make([]NIFSkinPartitionBlockRaw, int(count)),
	}
	for partitionIndex := range raw.Partitions {
		partition := &raw.Partitions[partitionIndex]
		if partition.NumVertices, err = cursor.u16(); err != nil {
			return NIFSkinPartitionRaw{}, fmt.Errorf("partition %d vertex count: %w", partitionIndex, err)
		}
		if partition.NumTriangles, err = cursor.u16(); err != nil {
			return NIFSkinPartitionRaw{}, fmt.Errorf("partition %d triangle count: %w", partitionIndex, err)
		}
		if partition.NumBones, err = cursor.u16(); err != nil {
			return NIFSkinPartitionRaw{}, fmt.Errorf("partition %d bone count: %w", partitionIndex, err)
		}
		if partition.NumStrips, err = cursor.u16(); err != nil {
			return NIFSkinPartitionRaw{}, fmt.Errorf("partition %d strip count: %w", partitionIndex, err)
		}
		if partition.BonesPerVertex, err = cursor.u16(); err != nil {
			return NIFSkinPartitionRaw{}, fmt.Errorf("partition %d bones-per-vertex: %w", partitionIndex, err)
		}
		partition.Bones, err = readNIFU16Slice(&cursor, int(partition.NumBones), fmt.Sprintf("partition %d bones", partitionIndex))
		if err != nil {
			return NIFSkinPartitionRaw{}, err
		}
		partition.HasVertexMap = true
		if header.VersionCode >= 0x0a010000 {
			if partition.HasVertexMap, err = readNIFFlag(&cursor, fmt.Sprintf("partition %d vertex-map present", partitionIndex)); err != nil {
				return NIFSkinPartitionRaw{}, err
			}
		}
		if partition.HasVertexMap {
			partition.VertexMap, err = readNIFU16Slice(
				&cursor,
				int(partition.NumVertices),
				fmt.Sprintf("partition %d vertex map", partitionIndex),
			)
			if err != nil {
				return NIFSkinPartitionRaw{}, err
			}
		}
		partition.HasWeights = true
		if header.VersionCode >= 0x0a010000 {
			if partition.HasWeights, err = readNIFFlag(&cursor, fmt.Sprintf("partition %d weights present", partitionIndex)); err != nil {
				return NIFSkinPartitionRaw{}, err
			}
		}
		if partition.HasWeights {
			weightCount := int(partition.NumVertices) * int(partition.BonesPerVertex)
			partition.Weights, err = readNIFFloat32Slice(
				&cursor,
				weightCount,
				fmt.Sprintf("partition %d weights", partitionIndex),
			)
			if err != nil {
				return NIFSkinPartitionRaw{}, err
			}
		}
		partition.StripLengths, err = readNIFU16Slice(
			&cursor,
			int(partition.NumStrips),
			fmt.Sprintf("partition %d strip lengths", partitionIndex),
		)
		if err != nil {
			return NIFSkinPartitionRaw{}, err
		}
		partition.HasTriangles = true
		if header.VersionCode >= 0x0a010000 {
			if partition.HasTriangles, err = readNIFFlag(&cursor, fmt.Sprintf("partition %d topology present", partitionIndex)); err != nil {
				return NIFSkinPartitionRaw{}, err
			}
		}
		if partition.HasTriangles {
			if partition.NumStrips != 0 {
				partition.Strips = make([][]uint16, int(partition.NumStrips))
				for stripIndex, length := range partition.StripLengths {
					partition.Strips[stripIndex], err = readNIFU16Slice(
						&cursor,
						int(length),
						fmt.Sprintf("partition %d strip %d", partitionIndex, stripIndex),
					)
					if err != nil {
						return NIFSkinPartitionRaw{}, err
					}
				}
			} else {
				partition.Triangles, err = readNIFU16Slice(
					&cursor,
					int(partition.NumTriangles)*3,
					fmt.Sprintf("partition %d triangles", partitionIndex),
				)
				if err != nil {
					return NIFSkinPartitionRaw{}, err
				}
			}
		}
		if partition.HasBoneIndices, err = readNIFFlag(&cursor, fmt.Sprintf("partition %d bone-indices present", partitionIndex)); err != nil {
			return NIFSkinPartitionRaw{}, err
		}
		if partition.HasBoneIndices {
			boneIndexCount := int(partition.NumVertices) * int(partition.BonesPerVertex)
			partition.BoneIndices, err = readNIFU8Slice(
				&cursor,
				boneIndexCount,
				fmt.Sprintf("partition %d bone indices", partitionIndex),
			)
			if err != nil {
				return NIFSkinPartitionRaw{}, err
			}
		}
	}
	if cursor.remaining() != 0 {
		return NIFSkinPartitionRaw{}, fmt.Errorf(
			"NiSkinPartition record %d left %d unconsumed bytes",
			record.Index,
			cursor.remaining(),
		)
	}
	return raw, nil
}

func readNIFTransformRaw(cursor *nifPayload) (NIFTransformRaw, error) {
	var raw NIFTransformRaw
	var err error
	for index := range raw.Rotation {
		raw.Rotation[index], err = readNIFFloat32(cursor)
		if err != nil {
			return NIFTransformRaw{}, fmt.Errorf("rotation[%d]: %w", index, err)
		}
	}
	if raw.Translation, err = readNIFVec3(cursor); err != nil {
		return NIFTransformRaw{}, fmt.Errorf("translation: %w", err)
	}
	if raw.Scale, err = readNIFFloat32(cursor); err != nil {
		return NIFTransformRaw{}, fmt.Errorf("scale: %w", err)
	}
	return raw, nil
}

func readNIFFloat32Slice(
	cursor *nifPayload,
	count int,
	label string,
) ([]float32, error) {
	if count < 0 || uint64(count)*4 > uint64(cursor.remaining()) {
		return nil, fmt.Errorf("%s count %d exceeds remaining %d bytes", label, count, cursor.remaining())
	}
	values := make([]float32, count)
	for index := range values {
		value, err := readNIFFloat32(cursor)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", label, index, err)
		}
		values[index] = value
	}
	return values, nil
}

func readNIFU8Slice(
	cursor *nifPayload,
	count int,
	label string,
) ([]uint8, error) {
	if count < 0 || count > cursor.remaining() {
		return nil, fmt.Errorf("%s count %d exceeds remaining %d bytes", label, count, cursor.remaining())
	}
	values := make([]uint8, count)
	for index := range values {
		value, err := cursor.u8()
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", label, index, err)
		}
		values[index] = value
	}
	return values, nil
}
