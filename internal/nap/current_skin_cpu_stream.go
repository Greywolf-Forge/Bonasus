// SPDX-License-Identifier: MIT
package nap

import "errors"

const SkinCPUStreamUVSets = 4

type SkinCPUStreamLayout struct {
	FVF, Stride, PositionOffset, NormalOffset, UVOffset uint32
	UVCount                                             uint32
	VertexCount, IndexCount                             int
}

type SkinCPUStreamRenderer interface {
	SkinPaletteEpoch() (uint32, error)
	NewSkinCPUStream(CurrentGeometryDataDrawBorrow) (SkinCPUStreamResident, error)
}

type SkinCPUStreamResident interface {
	GeometryResident
	AttachSkinCPUStream(header uint32) error
	SkinCPUStreamValid() (bool, error)
	BeginSkinCPUStream(SkinCPUStreamLayout, uint16) (positions, normals []NIFVec3, err error)
	WriteSkinCPUStreamVertices(uvSets [][]NIFVec2, colors []NIFVec4, dirty uint16) error
	CompleteSkinCPUStream(indices []uint16, updateIndices bool) error
}

func (s *CurrentTree) PrepareSkinCPUStream(object int, renderer SkinCPUStreamRenderer, profile *SkinCPUProjection) (SkinCPUStreamResident, error) {
	if s == nil || !s.valid(object) || s.nodes[object].shape == nil {
		return nil, errors.New("ordinary Skin stream requires its reached CURRENT Geometry")
	}
	node := s.nodes[object]
	state := s.skins[node.skin]
	operands := currentSkinCPUStreamOperands{data: node.shape.currentData,
		selected: node.skin != nil && state != nil, read: state}
	operands.skin, operands.skinErr = s.SkinRendererBorrow(node.skin)
	if state != nil {
		operands.cache = state.cache
	}
	return prepareSkinCPUStream(operands, renderer, profile)
}

func prepareSkinCPUStream(operands currentSkinCPUStreamOperands, renderer SkinCPUStreamRenderer, profile *SkinCPUProjection) (SkinCPUStreamResident, error) {
	data := operands.data
	borrow, err := data.DrawBorrow()
	if err != nil {
		return nil, err
	}
	if renderer == nil || !operands.selected {
		return nil, unsupportedCurrent("ordinary Skin stream lacks its actual renderer or B8 owner")
	}
	if operands.skinErr != nil {
		return nil, operands.skinErr
	}
	if err = operands.skin.Admit(); err != nil {
		return nil, err
	}
	physical := borrow.data
	if !physical.hasValue() || (physical.current.kind != "NiTriShapeData" && physical.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("ordinary Skin stream requires its physical triangle Data")
	}
	old, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	var resident SkinCPUStreamResident
	cold := old == nil
	if cold {

		physical.maskConsistency(0x0fff, 0x8000)
		resident, err = renderer.NewSkinCPUStream(borrow)
		if err != nil {
			return resident, err
		}
		if resident == nil {
			return nil, errors.New("ordinary Skin allocator returned no actual Type2 descriptor")
		}
		if err = borrow.AttachType2RendererData(resident); err != nil {
			return resident, err
		}
		v := data.Value()
		header := uint32(v.DataFlags&0x3f) << 24
		if v.Normals != nil {
			header |= 0x00800000
		}
		if v.VertexColors != nil {
			header |= 0x00400000
		}
		if err = resident.AttachSkinCPUStream(header); err != nil {
			return resident, err
		}
		physical.orConsistency(0x0fff)
	} else {
		var ok bool
		resident, ok = old.(SkinCPUStreamResident)
		if !ok {
			return nil, unsupportedCurrent("ordinary Skin draw reached a different physical Data renderer descriptor")
		}
	}
	valid, err := resident.SkinCPUStreamValid()
	if err != nil {
		return resident, err
	}
	if cold && valid {
		return resident, unsupportedCurrent("new Type2 descriptor already claims a native vertex buffer")
	}
	if valid && physical.consistency()&0xf000 == 0x4000 {
		return resident, nil
	}
	if operands.cache == nil {
		return resident, unsupportedCurrent("ordinary Skin stream has no constructed physical cache")
	}
	dirty := physical.consistency() & 0x0fff
	stamp := operands.cache.stamp
	epoch, err := renderer.SkinPaletteEpoch()
	if err != nil {
		return resident, err
	}
	if stamp != epoch {
		dirty |= 3
		epoch, err = renderer.SkinPaletteEpoch()
		if err != nil {
			return resident, err
		}
		operands.cache.stamp = epoch
	}
	if physical.consistency()&0xf000 == 0x8000 || !valid {
		dirty = 0x0fff
	}
	value, layout, err := operands.streamInputs(physical)
	if err != nil {
		return resident, err
	}
	writeVertices := dirty&^uint16(0x10) != 0
	if writeVertices {
		positions, normals, err := resident.BeginSkinCPUStream(layout, dirty)
		if err != nil {
			return resident, err
		}
		if len(positions) != layout.VertexCount || len(normals) != layout.VertexCount {
			return resident, unsupportedCurrent("ordinary Skin stream lacks its actual writable P/N extent")
		}
		if dirty&1 != 0 {

			if err = profile.deformOperands(operands.read, value, positions, normals); err != nil {
				return resident, err
			}
		}
		if err = resident.WriteSkinCPUStreamVertices(value.UVSets, value.VertexColors, dirty); err != nil {
			return resident, err
		}
	}
	updateIndices := value.TriangleIndices != nil && dirty&0x30 != 0
	if writeVertices || updateIndices {
		if err = resident.CompleteSkinCPUStream(value.TriangleIndices, updateIndices); err != nil {
			return resident, err
		}
	}
	if !resident.GeometryReady() {
		return resident, unsupportedCurrent("ordinary Skin stream has not completed its actual native surface")
	}
	physical.maskConsistency(0xf000, 0)
	return resident, nil
}

func (op currentSkinCPUStreamOperands) streamInputs(physical *CurrentGeometryData) (NIFTriShapeDataRaw, SkinCPUStreamLayout, error) {
	data := op.data
	if !data.hasValue() {
		return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, unsupportedCurrent("ordinary Skin stream lacks its applied Data observation")
	}
	if op.plotContour != nil {

		borrow, err := data.DrawBorrow()
		if err != nil {
			return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, err
		}
		allocation, err := borrow.plotContourAllocation()
		if err != nil {
			return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, err
		}
		if !data.snapshot || !data.private || data.ModifiedStreams() || data.rendererSource != physical ||
			borrow.data != physical || allocation != op.plotContour || data.allocation != allocation {
			return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, unsupportedCurrent("Plot Skin lost its frozen contour allocation")
		}
	} else if err := admitCurrentSkinCPUStreamInputs(data, physical); err != nil {
		return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, err
	}
	v := data.Value()
	count := int(v.VertexCount)
	uvCount := uint32(v.DataFlags & 0x3f)
	if v.SourceStrips != nil {
		list, err := stripTriangleList(v)
		if err != nil {
			return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, err
		}

		v.TriangleIndices = list
	}

	if !v.HasNormals && len(v.Normals) == 0 {
		v.HasNormals, v.Normals = true, make([]NIFVec3, count)
	}
	if uvCount == 0 && len(v.UVSets) == 0 {
		uvCount, v.UVSets = 1, [][]NIFVec2{make([]NIFVec2, count)}
	} else if uvCount > SkinCPUStreamUVSets && len(v.UVSets) == int(uvCount) {
		uvCount, v.UVSets = SkinCPUStreamUVSets, v.UVSets[:SkinCPUStreamUVSets]
	}
	if count == 0 || !v.HasVertices || len(v.Vertices) != count || !v.HasNormals || len(v.Normals) != count ||
		v.HasVertexColors != (v.VertexColors != nil) || (v.HasVertexColors && len(v.VertexColors) != count) || !skinCPUNormalSpace(v) ||
		uvCount == 0 || uvCount > SkinCPUStreamUVSets || len(v.UVSets) != int(uvCount) ||
		!v.HasTriangles || len(v.TriangleIndices) != int(v.TriangleCount)*3 || len(v.TriangleIndices) == 0 {
		return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, unsupportedCurrent("ordinary Skin requires its actual nonpartition P/N/UV0 triangle-list streams")
	}
	for _, uv := range v.UVSets {
		if len(uv) != count {
			return NIFTriShapeDataRaw{}, SkinCPUStreamLayout{}, unsupportedCurrent("ordinary Skin requires its actual nonpartition P/N/UV0 triangle-list streams")
		}
	}

	fvf, uvOffset := uint32(0x12)|uvCount<<8, uint32(24)
	if v.HasVertexColors {
		fvf |= 0x40
		uvOffset += 4
	}
	return v, SkinCPUStreamLayout{FVF: fvf, Stride: uvOffset + uvCount*8,
		PositionOffset: 0, NormalOffset: 12, UVOffset: uvOffset, UVCount: uvCount,
		VertexCount: count, IndexCount: len(v.TriangleIndices)}, nil
}

func stripTriangleList(v NIFTriShapeDataRaw) ([]uint16, error) {
	topology := v.SourceStrips
	if len(topology.Lengths) != len(topology.Strips) || topology.TriangleCount != v.TriangleCount {
		return nil, unsupportedCurrent("ordinary Skin strip header disagrees with its point rows")
	}
	list := make([]uint16, 0, int(v.TriangleCount)*3)
	for i, strip := range topology.Strips {
		if len(strip) < 2 || len(strip) != int(topology.Lengths[i]) {
			return nil, unsupportedCurrent("ordinary Skin strip %d has no primitive window", i)
		}
		for j, point := range strip {
			if int(point) >= len(v.Vertices) {
				return nil, unsupportedCurrent("ordinary Skin strip %d leaves its vertex stream", i)
			}
			if j < 2 {
				continue
			}
			a, b := strip[j-2], strip[j-1]
			if j&1 != 0 {
				a, b = b, a
			}
			list = append(list, a, b, point)
		}
	}
	return list, nil
}

func admitCurrentSkinCPUStreamInputs(data, physical *CurrentGeometryData) error {
	if !data.ModifiedStreams() {
		_, err := data.StaticSourceAllocation()
		return err
	}
	if data.private || data.source == nil || data.allocation == nil || data.sourceRecord < 0 {
		return unsupportedCurrent("ordinary Skin mutable input requires imported physical streams")
	}
	const morph = currentGeometryVertices | currentGeometryNormals | currentGeometryTangents | currentGeometryBitangents
	if other := data.modified &^ currentGeometryUV; other != 0 && (!data.morphApplied || other&^morph != 0) {
		return unsupportedCurrent("ordinary Skin mutable input requires complete Morph or UV streams")
	}
	if physical == nil || physical.current == nil || physical.snapshot || physical.private ||
		!physical.current.loaded || physical.source != data.source ||
		physical.sourceRecord != data.sourceRecord || physical.allocation != data.allocation {
		return unsupportedCurrent("ordinary Skin input lost its actual imported Data allocation")
	}
	if data.snapshot {
		if data.current != nil || data.rendererSource != physical {
			return unsupportedCurrent("ordinary Skin snapshot lost its physical Data borrow")
		}
	} else if data != physical {
		return unsupportedCurrent("ordinary Skin input is not its physical Data or detached observation")
	}
	if physical.consistency()&0xf000 != 0x8000 {
		return unsupportedCurrent("ordinary Skin input requires the reached dynamic Type2 data profile")
	}
	return nil
}
