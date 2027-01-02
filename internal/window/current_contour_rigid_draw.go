//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type currentContourRigidOperands struct {
	*nap.CurrentRigidDrawObservation
	window *Window
}

var _ currentRigidDrawOperands = currentContourRigidOperands{}

func (v currentContourRigidOperands) prepareContourType1Resident() (*residentGeometry, error) {
	if v.CurrentRigidDrawObservation == nil || (!v.IsCommonContour() && !v.IsPlotContour() && !v.IsProjectedCommonContour()) || v.window == nil {
		return nil, errors.New("contour Type1 receiver lacks its sealed immutable row")
	}
	pool, err := v.window.SharedGeometryResidency()
	if err != nil {
		return nil, err
	}
	allocation, err := v.ContourType1Allocation()
	if err != nil {
		return nil, err
	}
	borrow, err := v.DataBorrow()
	if err != nil {
		return nil, err
	}
	held, err := v.PrepareContourType1(currentContourType1Renderer{pool: pool, row: v.CurrentRigidDrawObservation})
	if err != nil {
		return nil, err
	}
	r, ok := held.(*residentGeometry)
	if !ok || r == nil || r.pool != pool || r.contourAllocation != allocation || !r.contourBorrow.SameOwner(borrow) {
		return nil, errors.New("contour Type1 preparation lost its actual pool descriptor")
	}
	if err := r.checkContourType1(); err != nil {
		return nil, err
	}

	if !r.GeometryReady() || r.native == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "contour Type1 native surface has not completed"}
	}
	return r, nil
}

func (l *Land) appendCurrentContourType1Part(pass *currentUnitDrawPass, row *nap.CurrentRigidDrawObservation, shape *nap.RestShape, bind func(*nap.RestShape, *spatialPart) (cachedTexture, error)) error {
	allocation, err := row.ContourType1Allocation()
	if err != nil {
		return err
	}
	value := *shape
	value.Positions, value.Normals = value.Data.Vertices, value.Data.Normals
	return l.appendCurrentRigidAllocatedPart(pass, row.Occurrence(), &value, allocation, bind)
}

type currentContourType1Renderer struct {
	pool *GeometryResidency
	row  *nap.CurrentRigidDrawObservation
}

var _ nap.ContourType1Renderer = currentContourType1Renderer{}
var _ nap.ContourType1Resident = (*residentGeometry)(nil)

func (v currentContourType1Renderer) NewContourType1(data *nap.CurrentGeometryData, borrow nap.CurrentGeometryDataDrawBorrow) (nap.ContourType1Resident, error) {
	p := v.pool
	if err := p.check(); err != nil {
		return nil, err
	}
	if data == nil || borrow.IsNull() || v.row == nil {
		return nil, errors.New("contour Type1 constructor lost its physical Data operand")
	}

	allocation, err := v.row.ContourType1Allocation()
	if err != nil {
		return nil, err
	}
	if allocation == nil {
		return nil, errors.New("contour Type1 constructor lacks its physical allocation")
	}
	captured, err := v.row.DataBorrow()
	if err != nil {
		return nil, err
	}
	if !captured.SameOwner(borrow) {
		return nil, errors.New("contour Type1 constructor changed its captured Data borrow")
	}
	held, err := newCurrentType1Resident(p, data, borrow, allocation, false)
	if err != nil {
		return nil, err
	}
	r, ok := held.(*residentGeometry)
	if !ok || r == nil {
		return nil, errors.New("contour Type1 constructor lost its actual empty descriptor")
	}
	if v.row.IsProjectedCommonContour() {
		r.projectedContour, err = v.row.ProjectedContourType1Identity()
		if err != nil {
			return nil, err
		}
	}
	return r, nil
}

func newCurrentType1Resident(p *GeometryResidency, data *nap.CurrentGeometryData, borrow nap.CurrentGeometryDataDrawBorrow, allocation *nap.CurrentGeometryAllocation, source bool) (nap.CurrentType1Resident, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if data == nil || borrow.IsNull() || allocation == nil {
		return nil, errors.New("Type1 constructor lacks its physical Data allocation")
	}

	actual, err := data.DrawBorrow()
	if err != nil {
		return nil, err
	}
	if !actual.SameOwner(borrow) {
		return nil, errors.New("contour Type1 constructor changed its physical Data borrow")
	}
	held, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	if held != nil || p.resources[data] != nil {
		return nil, errors.New("contour Type1 cold constructor contradicts an existing descriptor")
	}
	return &residentGeometry{contourData: data, contourBorrow: borrow, contourAllocation: allocation,
		contourRequested: p, sourceType1: source}, nil
}

func (r *residentGeometry) currentType1Allocation() (*nap.CurrentGeometryAllocation, error) {
	if !r.projectedContour.IsZero() {
		if r.sourceType1 || !r.projectedContour.SameOwner(r.contourBorrow) {
			return nil, errors.New("projected Type1 descriptor changed its sealed Data identity")
		}
		return r.projectedContour.Allocation()
	}
	if r.sourceType1 {
		return r.contourBorrow.SourceType1Allocation()
	}
	return r.contourBorrow.AttachedContourType1Allocation()
}

func (r *residentGeometry) AttachContourType1(header uint32) error {
	if r == nil || r.contourData == nil || r.contourClosed || r.pool != nil || r.contourRequested == nil || r.contourAllocation == nil || r.native != nil {
		return errors.New("contour Type1 descriptor has no fresh pool attachment")
	}
	p := r.contourRequested
	if err := p.check(); err != nil {
		return err
	}
	allocation, err := r.currentType1Allocation()
	if err != nil {
		return err
	}
	if allocation != r.contourAllocation {
		return errors.New("contour Type1 descriptor changed its physical allocation")
	}
	held, err := r.contourBorrow.RendererData()
	if err != nil {
		return err
	}
	if held != r || p.resources[r.contourData] != nil {
		return errors.New("contour Type1 pool attachment preceded its physical Data slot")
	}
	r.contourHeader, r.pool, r.contourRequested = header, p, nil
	p.resources[r.contourData] = r
	return nil
}

func (r *residentGeometry) checkContourType1() error {
	if r == nil || r.contourData == nil || r.pool == nil || r.contourRequested != nil || r.contourAllocation == nil {
		return errors.New("contour Type1 lacks its attached physical descriptor")
	}
	if r.contourClosed {
		return nap.ErrCurrentGeometryDrawRetired
	}
	if err := r.pool.check(); err != nil {
		return err
	}
	if r.pool.resources[r.contourData] != r {
		return errors.New("contour Type1 lost its physical Data pool registration")
	}
	allocation, err := r.currentType1Allocation()
	if err != nil {
		return err
	}
	if allocation != r.contourAllocation {
		return errors.New("contour Type1 descriptor changed its physical allocation")
	}
	held, err := r.contourBorrow.RendererData()
	if err != nil {
		return err
	}
	if held != r {
		return errors.New("contour Type1 lost its actual Data+3C descriptor")
	}
	return nil
}

func (r *residentGeometry) ContourType1Valid() (bool, error) {
	if err := r.checkContourType1(); err != nil {
		return false, err
	}

	return r.native != nil, nil
}

func (r *residentGeometry) CompleteContourType1(frozen nap.NIFTriShapeDataRaw, dirty uint16) error {
	if err := r.checkContourType1(); err != nil {
		return err
	}
	if r.native != nil {
		return &nap.UnsupportedCurrent{Operation: "contour Type1 warm dirty update requires its reached mutable stream receiver"}
	}
	if dirty != 0x0fff {
		return errors.New("contour Type1 cold surface lacks its local full-upload mask")
	}
	header := uint32(frozen.DataFlags&0x3f) << 24
	if frozen.Normals != nil {
		header |= 0x00800000
	}
	if frozen.VertexColors != nil {
		header |= 0x00400000
	}
	if header != r.contourHeader {
		return errors.New("contour Type1 frozen streams changed the attached descriptor layout")
	}
	p := r.pool
	native, vertices, uvSets, err := p.queueGeometryValue(frozen, false)
	if err != nil {
		return err
	}
	r.native, r.vertices, r.uvSets = native, vertices, uvSets
	r.ready.Store(false)
	p.pending = append(p.pending, r)
	p.uploads++
	if err := p.FlushGeometry(); err != nil {
		return err
	}
	if !r.GeometryReady() {
		return errors.New("contour Type1 native surface did not complete")
	}
	return nil
}
