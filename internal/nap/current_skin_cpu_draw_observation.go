// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentSkinCPUDrawObservation struct {
	currentDrawObservation
	plotContour  *CurrentGeometryAllocation
	shader       *CurrentGeometryShader
	shaderErr    error
	skinHandle   *CurrentSkinInstance
	skinBorrow   CurrentSkinRendererBorrow
	skinErr      error
	partition    currentSkinPartitionDrawObservation
	partitionErr error
	cache        *currentSkinCache
	cpu          currentSkinCPUFrozenOperands
}

func (s *CurrentTree) CaptureCurrentSkinCPUDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentSkinCPUDrawObservation, error) {
	skinDraw := currentDrawFamilyCapture{skin: true}
	row, err := s.captureCurrentDefaultDraw(item, eye, basis, &skinDraw)
	if err != nil {
		return nil, err
	}
	return s.captureSkinCPUDrawObservation(row, item, &skinDraw), nil
}

func (s *CurrentTree) captureSkinCPUDrawObservation(row currentDrawObservation, item CurrentDrawObject,
	skinDraw *currentDrawFamilyCapture) *CurrentSkinCPUDrawObservation {
	out := new(CurrentSkinCPUDrawObservation)
	handle := s.nodes[item.Object].skin
	state := s.skins[handle]
	out.currentDrawObservation, out.skinHandle = row, handle
	out.shader, out.shaderErr = skinDraw.shader, skinDraw.shaderErr
	out.cache, out.cpu = state.cache, captureCurrentSkinCPUOperands(state)
	out.skinBorrow, out.skinErr = s.SkinRendererBorrow(handle)
	out.partition, out.partitionErr = currentSkinPartitionForDraw(handle, state)
	return out
}

type skinCPUAccumulation struct {
	vertices, normals *NIFVec3
	pn                []NIFVec3
}

func (o *CurrentSkinCPUDrawObservation) ProjectSkinCPUStreams() {
	d := o.shape.currentData
	if o.skinErr != nil || o.shaderErr != nil || o.shader != nil ||
		d == nil || !d.snapshot || !d.hasValue() || o.cpu.projected != nil {
		return
	}
	v := d.Value()
	n := int(v.VertexCount)
	if n == 0 || len(v.Vertices) != n || len(v.Normals) != n {
		return
	}
	pn := make([]NIFVec3, 2*n)
	if err := accumulateSkinCPU(&o.cpu, v, pn[:n:n], pn[n:]); err == nil {
		o.cpu.projected = &skinCPUAccumulation{&v.Vertices[0], &v.Normals[0], pn}
	}
}

func (a *skinCPUAccumulation) copyInto(v NIFTriShapeDataRaw, positions, normals []NIFVec3) bool {
	if a == nil {
		return false
	}

	n := int(v.VertexCount)
	if n == 0 || len(a.pn) != 2*n || len(positions) != n || len(normals) != n ||
		!v.HasVertices || !v.HasNormals || len(v.Vertices) != n || len(v.Normals) != n ||
		!skinCPUNormalSpace(v) ||
		a.vertices != &v.Vertices[0] || a.normals != &v.Normals[0] {
		return false
	}
	copy(positions, a.pn[:n])
	copy(normals, a.pn[n:])
	return true
}

func (o *CurrentSkinCPUDrawObservation) GeometryShader() (*CurrentGeometryShader, error) {
	return o.shader, o.shaderErr
}

func (o *CurrentSkinCPUDrawObservation) SkinInstance() *CurrentSkinInstance { return o.skinHandle }
func (o *CurrentSkinCPUDrawObservation) SkinRendererBorrow() (CurrentSkinRendererBorrow, error) {
	return o.skinBorrow, o.skinErr
}

func (o *CurrentSkinCPUDrawObservation) CurrentSkinHardwareWithCapabilities(capabilities func() (SkinRendererCapabilities, error), program SkinShaderReceiver) (bool, error) {
	if o == nil || o.shape.currentData == nil {
		return false, errors.New("Skin draw capability lacks physical GeometryData")
	}
	return currentSkinHardwareQuery(o.shape.currentData, func() (currentSkinPartitionDrawObservation, error) {
		return o.partition, o.partitionErr
	}, func() (bool, error) {
		if capabilities == nil {
			return false, errors.New("Skin draw lacks its actual renderer capability receiver")
		}
		caps, err := capabilities()
		if err != nil {
			return false, err
		}
		return SkinHardwareCapability(caps, func() (SkinShaderReceiver, error) { return program, nil })
	})
}

func (o *CurrentSkinCPUDrawObservation) PrepareSkinCPUStream(renderer SkinCPUStreamRenderer, profile *SkinCPUProjection) (SkinCPUStreamResident, error) {
	if o == nil {
		return nil, errors.New("ordinary Skin stream requires its reached CURRENT Geometry")
	}
	return prepareSkinCPUStream(currentSkinCPUStreamOperands{
		data: o.shape.currentData, selected: o.skinHandle != nil, plotContour: o.plotContour,
		skin: o.skinBorrow, skinErr: o.skinErr, cache: o.cache, read: &o.cpu,
	}, renderer, profile)
}
