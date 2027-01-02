//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type GeometryResidency struct {
	sourceTextureRelease   sourceTextureReleaseOwner
	privateSceneImageCalls privateSceneImageCallOwner
	sourceTexturePolicy    *SourceTexturePolicy
	sourceTextureResidents []*residentSourceTexture
	updatePixels           []byte
	renderedImages         []*residentRenderedImage
	privateImageGroups     []*privateSceneRenderTargetGroup
	privateSceneImagePool  *presentation.PrivateSceneImagePool
	unitSkinPartitions     []*residentUnitSkinPartition
	unitPrograms           []*currentUnitProgram
	w                      *Window
	skinCPU                *nap.SkinCPUProjection
	resources              map[*nap.CurrentGeometryData]*residentGeometry
	particleDataResidents  map[currentParticleDataKey]*residentParticleData
	skinCPUDataResidents   map[nap.CurrentGeometryDataDrawBorrow]*residentSkinCPUStream
	generatedDataResidents map[nap.CurrentGeometryDataDrawBorrow]*residentGeneratedData
	pending                []pendingGeometry
	uploads, flushes       int
	closed                 bool
}

type pendingGeometry interface {
	currentVertexDataOwner
	markGeometryReady()
}

type residentGeometry struct {
	pool             *GeometryResidency
	native           *C.x5_unit_mesh_data
	ready            atomic.Bool
	vertices, uvSets int
	flatTopology     bool

	contourData       *nap.CurrentGeometryData
	contourBorrow     nap.CurrentGeometryDataDrawBorrow
	contourAllocation *nap.CurrentGeometryAllocation
	contourRequested  *GeometryResidency
	contourHeader     uint32
	contourClosed     bool
	sourceType1       bool
	projectedContour  nap.CurrentProjectedContourType1Identity
}

func (r *residentGeometry) GeometryReady() bool { return r != nil && r.ready.Load() }
func (r *residentGeometry) markGeometryReady()  { r.ready.Store(true) }

func (p *GeometryResidency) discardPending(target pendingGeometry) {
	p.pending = slices.DeleteFunc(p.pending, func(held pendingGeometry) bool { return held == target })
}

func (w *Window) NewGeometryResidency() (*GeometryResidency, error) {
	if err := w.check(); err != nil {
		return nil, err
	}
	p := &GeometryResidency{w: w, skinCPU: nap.NewSkinCPUProjection(), resources: make(map[*nap.CurrentGeometryData]*residentGeometry)}
	p.sourceTextureRelease.threadID = w.tid
	p.privateSceneImageCalls.threadID = w.tid
	if w.geometryPools == nil {
		w.geometryPools = make(map[*GeometryResidency]struct{})
	}
	w.geometryPools[p] = struct{}{}
	return p, nil
}

func (w *Window) SharedGeometryResidency() (*GeometryResidency, error) {
	access, err := w.drawAccess()
	if err != nil {
		return nil, err
	}
	return access.sharedGeometry()
}

func (a drawAccess) sharedGeometry() (*GeometryResidency, error) {
	w := a.window
	if w.sharedGeometry == nil {
		pool, err := w.NewGeometryResidency()
		if err != nil {
			return nil, err
		}
		w.sharedGeometry = pool
	}
	if w.sharedGeometry.closed || w.native == nil {
		return nil, errors.New("retired geometry residency owner")
	}
	if w.sharedGeometry.w != w {
		return nil, errors.New("shared geometry belongs to another Window")
	}
	return w.sharedGeometry, nil
}

func (p *GeometryResidency) check() error {
	if p == nil || p.closed {
		return errors.New("retired geometry residency owner")
	}
	return p.w.check()
}

func (p *GeometryResidency) QueueGeometry(data *nap.CurrentGeometryData) (nap.GeometryResident, bool, error) {
	if err := p.check(); err != nil {
		return nil, false, err
	}
	if data == nil {
		return nil, false, errors.New("missing physical SOURCE Data")
	}

	if _, err := data.DrawBorrow(); err != nil {
		return nil, false, err
	}
	if held := data.Resident(); held != nil {
		r, ok := held.(*residentGeometry)
		if !ok || r.pool != p || r.native == nil {
			return nil, false, errors.New("SOURCE Data belongs to another or retired renderer owner")
		}
		return r, !r.GeometryReady(), nil
	}
	if r := p.resources[data]; r != nil {
		return r, !r.GeometryReady(), nil
	}
	native, vertices, uvSets, err := p.queueGeometryValue(data.Value(), data.FlatTopology())
	if err != nil {
		return nil, false, err
	}
	r := &residentGeometry{pool: p, native: native, vertices: vertices, uvSets: uvSets}
	r.flatTopology = data.FlatTopology()
	p.resources[data] = r
	p.pending = append(p.pending, r)
	p.uploads++
	return r, true, nil
}

func (actual RendererIdentity) currentSharedUploadIndices(d nap.NIFTriShapeDataRaw) ([]int32, error) {
	if _, err := actual.WorldSourceDisplayTypedADD(); err != nil {
		return nil, err
	}
	return currentFlatUploadIndices(d, actual.Backend == RendererCompatibility)
}

func (p *GeometryResidency) queueGeometryValue(d nap.NIFTriShapeDataRaw, flat bool) (*C.x5_unit_mesh_data, int, int, error) {
	if d.AdditionalGeometryData != -1 {
		return nil, 0, 0, &nap.UnsupportedCurrent{Operation: "cold renderer additional geometry streams require their typed layout"}
	}
	var indices []int32
	var err error
	if flat {
		actual, errIdentity := p.w.RendererIdentity()
		if errIdentity != nil {
			return nil, 0, 0, errIdentity
		}
		indices, err = actual.currentSharedUploadIndices(d)
	} else {
		indices, err = currentStaticUploadIndices(d)
	}
	if err != nil {
		return nil, 0, 0, err
	}
	n := len(d.Vertices)

	d.UVSets = d.UVSets[:min(len(d.UVSets), 3)]
	for _, stream := range [][]nap.NIFVec3{d.Normals, d.Tangents, d.Bitangents} {
		if len(stream) != 0 && len(stream) != n {
			return nil, 0, 0, errors.New("cold renderer source basis extent mismatch")
		}
	}
	for _, uv := range d.UVSets {
		if len(uv) != n {
			return nil, 0, 0, errors.New("cold renderer source UV extent mismatch")
		}
	}
	if len(d.VertexColors) != 0 && len(d.VertexColors) != n {
		return nil, 0, 0, errors.New("cold renderer source color extent mismatch")
	}
	points := make([][3]float32, n)
	for i, v := range d.Vertices {
		points[i] = [3]float32{v.X, v.Z, -v.Y}
	}
	var uv0, uv1, uv2 []nap.NIFVec2
	if len(d.UVSets) > 0 {
		uv0 = d.UVSets[0]
	}
	if len(d.UVSets) > 1 {
		uv1 = d.UVSets[1]
	}
	if len(d.UVSets) > 2 {
		uv2 = d.UVSets[2]
	}
	custom1, custom2 := d.Tangents, d.Bitangents
	var custom3 [][4]byte
	if len(d.VertexColors) > 0 {
		custom3 = make([][4]byte, n)
		for i, v := range d.VertexColors {
			custom3[i] = packedCityColor(v)
		}
	}
	var failure C.x5_win_error
	native := C.x5_unit_mesh_data_queue(p.w.native,
		(*C.float)(unsafe.Pointer(unsafe.SliceData(points))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(uv0))), (*C.float)(unsafe.Pointer(unsafe.SliceData(uv1))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(d.Normals))), (*C.float)(unsafe.Pointer(unsafe.SliceData(custom1))), (*C.float)(unsafe.Pointer(unsafe.SliceData(custom2))),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(custom3))), C.size_t(n), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(indices))), C.size_t(len(indices)), (*C.float)(unsafe.Pointer(unsafe.SliceData(uv2))), &failure)
	if native == nil {
		return nil, 0, 0, errors.New(C.GoString(&failure.text[0]))
	}
	return native, n, len(d.UVSets), nil
}

func (p *GeometryResidency) prepareRigidRawMesh(d nap.NIFTriShapeDataRaw, declaration *nap.CurrentShaderDeclaration) (*C.x5_unit_mesh_data, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	native, vertices, uvSets, err := p.queueGeometryValue(d, false)
	if err != nil {
		return nil, err
	}
	r := &residentGeometry{pool: p, native: native, vertices: vertices, uvSets: uvSets}
	p.pending = append(p.pending, r)
	p.uploads++
	if err = p.FlushGeometry(); err != nil {
		p.discardPending(r)
		C.x5_unit_mesh_data_drop(native)
		return nil, err
	}
	if err = p.validateRigidRawDeclaration(r, declaration); err != nil {
		C.x5_unit_mesh_data_drop(native)
		return nil, err
	}
	return native, nil
}

func (p *GeometryResidency) FlushGeometry() error {
	if err := p.check(); err != nil {
		return err
	}
	var failure C.x5_win_error
	if C.x5_unit_mesh_data_flush(p.w.native, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	p.flushes++
	for i, r := range p.pending {
		owner, native := r.currentVertexData()
		if owner != p || native == nil {
			p.removeCompletedPrefix(i)
			return errors.New("pending geometry lost its attached renderer descriptor")
		}
		if C.x5_unit_mesh_data_complete(native, &failure) == 0 {
			p.removeCompletedPrefix(i)
			return errors.New(C.GoString(&failure.text[0]))
		}
		r.markGeometryReady()
	}
	p.removeCompletedPrefix(len(p.pending))
	return nil
}

func (p *GeometryResidency) removeCompletedPrefix(count int) {
	p.pending = slices.Delete(p.pending, 0, count)
}

func (p *GeometryResidency) Close() error {
	if p == nil || p.closed {
		return nil
	}
	if err := p.w.check(); err != nil {
		return err
	}
	if p.w.sourceRendererFrameBusy() {
		return errors.New("geometry pool cannot retire through an owned SOURCE command scope")
	}
	if err := p.w.closePrivateSceneTargets(p); err != nil {
		return err
	}

	for _, program := range p.unitPrograms {
		if program.factoryTechnique != nil {
			if err := program.factoryTechnique.RetireTextures(p); err != nil {
				return err
			}
		}
	}
	if p.privateSceneImagePool != nil {
		if err := p.privateSceneImagePool.Close(); err != nil {
			return err
		}
	}
	if err := p.closeRenderedImageFactoryPrefixes(); err != nil {
		return err
	}

	p.sourceTextureRelease.close()

	clear(p.pending)
	p.pending = nil
	for _, r := range p.resources {
		r.ready.Store(false)
		r.pool = nil
		if r.native != nil {
			C.x5_unit_mesh_data_drop(r.native)
			r.native = nil
		}
		if r.contourData != nil {
			r.contourClosed = true
		}
	}
	for _, partition := range p.unitSkinPartitions {
		partition.close()
	}
	p.unitSkinPartitions = nil
	for _, particle := range p.particleDataResidents {
		particle.close()
	}
	p.particleDataResidents = nil
	for _, skin := range p.skinCPUDataResidents {
		skin.close()
	}
	p.skinCPUDataResidents = nil
	for _, generated := range p.generatedDataResidents {
		generated.close()
	}
	p.generatedDataResidents = nil
	for _, program := range p.unitPrograms {
		program.close()
	}
	for _, texture := range p.sourceTextureResidents {
		texture.dropSourceTextureOnOwner(sourceDropPoolClose)
	}
	p.sourceTextureResidents = nil
	p.updatePixels = nil
	p.sourceTexturePolicy = nil
	p.unitPrograms = nil
	p.resources = nil
	p.closed = true
	delete(p.w.geometryPools, p)

	p.privateSceneImageCalls.close()
	return nil
}

type residentSpatial struct {
	resource      *residentGeometry
	transform     [12]float64
	baseUV, auxUV int
	contourType1  bool
}

func (part *spatialPart) retainedShader(code string) string {
	r := part.resident
	if r == nil {
		return code
	}
	selectUV := func(index int) string {
		if index < 0 {
			return "vec2(0.0)"
		}
		return fmt.Sprintf("retained_uv%d", index)
	}
	prefix := "vec2 retained_uv0=UV;vec2 retained_uv1=UV2;UV=" + selectUV(r.baseUV) + ";UV2=" + selectUV(r.auxUV) + ";"
	if strings.Contains(code, "void vertex(){") {
		return strings.Replace(code, "void vertex(){", "void vertex(){"+prefix, 1)
	}
	return code + "\nvoid vertex(){" + prefix + "}\n"
}

func rigidMeshBinding(data *nap.CurrentGeometryData) (nap.GeometryResident, *residentSkinCPUStream) {
	held := data.Resident()
	if stream, ok := held.(*residentSkinCPUStream); ok && stream != nil {
		return nil, stream
	}
	return held, nil
}

func needsRigidUpload(data *nap.CurrentGeometryData) bool {
	held, _ := rigidMeshBinding(data)
	return held == nil
}

func (w *Window) rigidDrawStreams(shape *nap.RestShape) error {
	data := shape.CurrentGeometryData()
	held, stream := rigidMeshBinding(data)
	if stream != nil {
		if err := stream.check(); err != nil {
			return err
		}
		borrow, err := data.DrawBorrow()
		if err != nil {
			return err
		}
		actual, err := borrow.RendererData()
		if err != nil {
			return err
		}
		if stream.pool.w != w || !borrow.SameOwner(stream.borrow) || actual != stream ||
			stream.target != nil || stream.writing != nil || shape.Bones != 0 {
			return errors.New("rigid draw lost its shared Type2 geometry descriptor")
		}
	}
	if held == nil {
		shape.Data = data.Value()
	}
	shape.Positions, shape.Normals = shape.Data.Vertices, shape.Data.Normals
	return nil
}

func (w *Window) prepareResidentSpatial(sh *nap.RestShape, part *spatialPart, slot int) error {
	if part.fixed != nil && part.fixed.detached {
		return nil
	}
	if part.currentGenerated != nil {
		return w.prepareGeneratedTexturedSpatial(sh, part, slot)
	}
	if part.currentSkin != nil {
		return w.prepareOrdinarySkinSpatial(sh, part, slot)
	}
	d := sh.CurrentGeometryData()
	var r *residentGeometry
	if part.resident != nil && part.resident.contourType1 {
		r = part.resident.resource
		if err := r.checkContourType1(); err != nil {
			return err
		}
		borrow, err := d.DrawBorrow()
		if err != nil {
			return err
		}
		if !borrow.SameOwner(r.contourBorrow) {
			return errors.New("contour Type1 binding changed its physical Data allocation")
		}
	} else {
		if d == nil {
			return nil
		}
		held, _ := rigidMeshBinding(d)
		if held == nil {
			return nil
		}
		var ok bool
		r, ok = held.(*residentGeometry)
		if !ok {
			return errors.New("draw requires its completed resident geometry owner")
		}
	}
	if !r.GeometryReady() || r.pool == nil || r.pool.w != w || r.native == nil {
		return errors.New("draw requires its completed resident geometry owner")
	}
	if part.resident == nil || sh.Bones != 0 || sh.Shader != "" || part.auxLighting || len(part.points) != r.vertices || part.indices != nil {
		return &nap.UnsupportedCurrent{Operation: "resident geometry requires its qualified rigid CURRENT instance binding"}
	}
	part.resident.resource = r
	part.resident.baseUV, part.resident.auxUV = -1, -1
	if slot >= 0 {
		if sh.Texturing == nil || slot >= len(sh.Texturing.Textures) {
			return errors.New("resident draw lacks its source UV descriptor")
		}
		part.resident.baseUV = int(sh.Texturing.Textures[slot].UVSet)
	}
	if part.auxUV != nil {
		if part.auxUVSet == nil {
			return &nap.UnsupportedCurrent{Operation: "resident draw lacks its explicit auxiliary source UV slot"}
		}
		part.resident.auxUV = int(*part.auxUVSet)
	}
	for _, slot := range []int{part.resident.baseUV, part.resident.auxUV} {
		if slot >= r.uvSets {
			return errors.New("resident draw UV outside its retained source layout")
		}
	}
	if part.colors != nil {
		if len(sh.Data.VertexColors) != len(part.colors) {
			return &nap.UnsupportedCurrent{Operation: "resident draw requires an unqualified per-instance color stream"}
		}
		for i, c := range part.colors {
			if c != packedCityColor(sh.Data.VertexColors[i]) {
				return &nap.UnsupportedCurrent{Operation: "resident draw cannot overwrite immutable source colors"}
			}
		}
	}
	return nil
}

func (w *Window) publishResidentTransform(part *spatialPart, transform [12]float64) error {
	if part.resident == nil {
		return errors.New("missing resident instance transform")
	}
	return w.publishCurrentObjectTransform(part, transform)
}

func (r *residentGeometry) sameNativeData(part *spatialPart) bool {
	return r != nil && r.native != nil && part.mesh != nil && C.x5_unit_mesh_data_same(r.native, part.mesh) != 0
}
