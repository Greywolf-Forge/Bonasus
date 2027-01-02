//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

type residentUnitSkinPartition struct {
	contact     unitContactStream
	pool        *GeometryResidency
	native      *C.x5_unit_mesh_data
	ready       atomic.Bool
	declaration []byte

	compiled                   *nap.CurrentShaderDeclaration
	stride                     uint32
	validated                  *nap.CurrentShaderDeclaration
	allocation                 *nap.CurrentGeometryAllocation
	vertices, triangles, bones uint16
	strips                     uint16
}

func (r *residentUnitSkinPartition) currentVertexData() (*GeometryResidency, *C.x5_unit_mesh_data) {
	if r == nil {
		return nil, nil
	}
	return r.pool, r.native
}
func (r *residentUnitSkinPartition) GeometryReady() bool { return r != nil && r.ready.Load() }
func (r *residentUnitSkinPartition) markGeometryReady() {
	r.ready.Store(true)
	if r.pool.w.measureAssets {
		r.pool.w.unitDrawWork.ResidentCompleted++
	}
}
func (r *residentUnitSkinPartition) close() {
	pool := r.pool
	r.pool = nil
	r.ready.Store(false)
	r.contact = unitContactStream{}
	r.compiled, r.validated = nil, nil
	if pool != nil {
		pool.discardPending(r)
	}
	if r.native != nil {
		C.x5_unit_mesh_data_drop(r.native)
		r.native = nil
	}
}

var _ nap.SkinGeometryResidencyBackend = (*GeometryResidency)(nil)

func (p *GeometryResidency) QueueSkinGeometry(data *nap.CurrentGeometryData, partition nap.CurrentSkinPartitionView, declaration *nap.CurrentShaderDeclaration) ([]nap.CurrentSkinResidencyEntry, error) {
	if err := partition.Admit(); err != nil {
		return nil, err
	}
	if err := p.check(); err != nil {
		return nil, err
	}
	if partition.Count() == 0 {
		return nil, &nap.UnsupportedCurrent{Operation: "cold Skin residency requires its actual partition blocks"}
	}
	var entries []nap.CurrentSkinResidencyEntry
	for index := 0; index < partition.Count(); index++ {
		resident, queued, err := p.queueRawSkinPartition(partition, index, data, declaration)
		if err != nil {
			return entries, err
		}
		if queued {
			entries = append(entries, nap.CurrentSkinResidencyEntry{Resident: resident, Stream: 0})
		}
	}
	return entries, nil
}

func (p *GeometryResidency) rawSkinPartition(view nap.CurrentSkinPartitionView, index int, data *nap.CurrentGeometryData, declaration *nap.CurrentShaderDeclaration) (*residentUnitSkinPartition, error) {
	resident, queued, err := p.queueRawSkinPartition(view, index, data, declaration)
	if err != nil {
		return resident, err
	}
	if queued {
		if err := p.FlushGeometry(); err != nil {
			return resident, err
		}
	}
	return resident, nil
}

func (p *GeometryResidency) queueRawSkinPartition(view nap.CurrentSkinPartitionView, index int, data *nap.CurrentGeometryData, declaration *nap.CurrentShaderDeclaration) (*residentUnitSkinPartition, bool, error) {

	if err := view.Admit(); err != nil {
		return nil, false, err
	}
	if err := p.check(); err != nil {
		return nil, false, err
	}
	if data == nil || data.Resident() != nil {
		return nil, false, &nap.UnsupportedCurrent{Operation: "raw partition upload cannot replace a GeometryData resident allocation"}
	}
	allocation, err := data.StaticSourceAllocation()
	if err != nil {
		return nil, false, err
	}
	first, firstErr := view.Resident(0)
	var layout []byte
	var stride uint32
	if cold, ok := first.(*residentUnitSkinPartition); silvestris.X2() && ok && cold != nil && cold.pool == p && declaration != nil && cold.compiled == declaration {
		layout, stride = cold.declaration, cold.stride
	} else {
		layout, stride, err = declaration.Layout()
		if err != nil {
			return nil, false, err
		}
	}
	if firstErr != nil {
		return nil, false, firstErr
	}
	if first == nil {

		descriptors := make([]nap.GeometryResident, view.Count())
		for blockIndex := range descriptors {
			block, err := view.Block(blockIndex)
			if err != nil {
				return nil, false, err
			}
			descriptors[blockIndex] = &residentUnitSkinPartition{compiled: declaration, stride: stride, declaration: layout, allocation: allocation, vertices: block.NumVertices, triangles: block.NumTriangles, bones: block.NumBones, strips: block.NumStrips}
		}
		if err := view.RetainResidents(descriptors, func(descriptor nap.GeometryResident) {
			r := descriptor.(*residentUnitSkinPartition)
			r.pool = p
			p.unitSkinPartitions = append(p.unitSkinPartitions, r)
		}); err != nil {
			return nil, false, err
		}
		first = descriptors[0]
	}
	block, err := view.Block(index)
	if err != nil {
		return nil, false, err
	}
	held, err := view.Resident(index)
	if err != nil {
		return nil, false, err
	}
	r, ok := held.(*residentUnitSkinPartition)
	if !ok || r.pool != p {
		return nil, false, errors.New("raw partition descriptor belongs to another/retired renderer or was not constructed")
	}
	if allocation != r.allocation || !bytes.Equal(layout, r.declaration) || block.NumVertices != r.vertices || block.NumTriangles != r.triangles || block.NumBones != r.bones || block.NumStrips != r.strips {
		return nil, false, &nap.UnsupportedCurrent{Operation: "changed raw partition requires its actual dynamic stream/retirement receiver"}
	}
	firstDescriptor, ok := first.(*residentUnitSkinPartition)
	if !ok || firstDescriptor.pool != p {
		return nil, false, errors.New("raw partition first descriptor belongs to another/retired renderer")
	}

	firstBlock := block
	if index > 0 {
		firstBlock, err = view.Block(0)
		if err != nil {
			return nil, false, err
		}
	}
	if firstBlock.NumStrips != firstDescriptor.strips {
		return nil, false, &nap.UnsupportedCurrent{Operation: "changed raw partition first topology requires its actual dynamic stream/retirement receiver"}
	}

	if err := currentSkinPartitionTopology(firstDescriptor.strips, r.strips); err != nil {
		return nil, false, err
	}
	if r.native != nil {

		if !r.GeometryReady() {
			if p.w.measureAssets {
				p.w.unitDrawWork.ResidentPending++
			}
			return r, true, nil
		}
		if p.w.measureAssets {
			p.w.unitDrawWork.ResidentHits++
		}
		return r, false, nil
	}
	raw, packedStride, err := declaration.PackSkinPartition(data, block)
	if err != nil {
		return nil, false, err
	}
	if packedStride != stride {
		return nil, false, errors.New("raw partition declaration changed during copy")
	}
	triangles, err := currentSkinPartitionUploadIndices(block)
	if err != nil {
		return nil, false, err
	}
	count := len(triangles)

	for vertex := 0; vertex < int(block.NumVertices); vertex++ {
		if vertex*4+4 > len(block.BoneIndices) {
			return nil, false, &nap.UnsupportedCurrent{Operation: "raw partition index pointer is short"}
		}
		for _, index := range block.BoneIndices[vertex*4 : vertex*4+4] {
			if uint16(index) >= block.NumBones {
				return nil, false, &nap.UnsupportedCurrent{Operation: "raw partition index exceeds the reached local palette count"}
			}
		}
	}
	if block.NumVertices == 0 || count == 0 {
		return nil, false, &nap.UnsupportedCurrent{Operation: "raw Unit receiver reached an empty native surface"}
	}
	vertices := int(block.NumVertices)
	points, normals, weights := make([][3]float32, vertices), make([][3]float32, vertices), make([][3]float32, vertices)
	uv, indices := make([][2]float32, vertices), make([][4]byte, vertices)
	var binormals, tangents [][3]float32
	var aux, extension [][2]float32
	if hasCurrentSkinBasis(declaration) {
		binormals = make([][3]float32, vertices)
		tangents = make([][3]float32, vertices)
		aux, extension = make([][2]float32, vertices), make([][2]float32, vertices)
	}

	for element := 0; element < len(layout)-8; element += 8 {
		offset := uint32(binary.LittleEndian.Uint16(layout[element+2:]))
		usage := layout[element+6]
		for vertex := 0; vertex < vertices; vertex++ {
			source := raw[uint32(vertex)*stride+offset:]
			f := func(component int) float32 {
				return math.Float32frombits(binary.LittleEndian.Uint32(source[4*component:]))
			}
			switch usage {
			case 0:
				points[vertex] = [3]float32{f(0), f(2), -f(1)}
			case 3:
				normals[vertex] = [3]float32{f(0), f(1), f(2)}
			case 5:
				uv[vertex] = [2]float32{f(0), f(1)}
			case 1:
				weights[vertex] = [3]float32{f(0), f(1), f(2)}
				if aux != nil {
					aux[vertex] = [2]float32{f(0), f(1)}
					extension[vertex][0] = f(2)
				}
			case 6:
				tangents[vertex] = [3]float32{f(0), f(1), f(2)}
			case 7:
				binormals[vertex] = [3]float32{f(0), f(1), f(2)}
			case 2:
				copy(indices[vertex][:], source[:4])
			}
		}
	}

	var failure C.x5_win_error
	custom1 := weights
	if aux != nil {
		custom1 = binormals
	}
	r.native = C.x5_unit_mesh_data_queue(p.w.native,
		(*C.float)(unsafe.Pointer(unsafe.SliceData(points))), (*C.float)(unsafe.Pointer(unsafe.SliceData(uv))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(aux))), (*C.float)(unsafe.Pointer(unsafe.SliceData(normals))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(custom1))), (*C.float)(unsafe.Pointer(unsafe.SliceData(tangents))),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(indices))), C.size_t(vertices),
		(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(triangles))), C.size_t(count),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(extension))), &failure)
	if r.native == nil {
		return nil, false, errors.New(C.GoString(&failure.text[0]))
	}

	if silvestris.X2() {
		r.contact = unitContactStream{points, weights, indices}
	}

	p.pending = append(p.pending, r)
	if p.w.measureAssets {
		p.w.unitDrawWork.ResidentColdQueued++

		p.w.unitDrawWork.ResidentColdBytes += uint64(len(points)*12 + len(uv)*8 + len(normals)*12 + len(custom1)*12 + len(tangents)*12 + len(aux)*8 + len(extension)*8 + len(indices)*4 + len(triangles)*4)
	}
	return r, true, nil
}
