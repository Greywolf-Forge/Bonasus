// SPDX-License-Identifier: MIT
package nap

import "errors"

func (o *CurrentRigidDrawObservation) IsCommonContour() bool {
	return o != nil && o.commonContour
}

func (s *CurrentTree) CaptureCurrentCommonContourDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentRigidDrawObservation, error) {
	family, err := s.ClassifyCurrentRigidDraw(item)
	if err != nil {
		return nil, err
	}
	if family != CurrentRigidDrawCommonContour {
		return nil, unsupportedCurrent("common contour draw requires its physical common metadata registration")
	}
	node := s.nodes[item.Object]
	life := node.effectLifetime
	if node.effectSnapshot || node.replaced || life == nil || life.terminal || life.retired {
		return nil, unsupportedCurrent("common contour draw requires its live physical Geometry")
	}
	out, err := s.captureCurrentDefaultDrawFields(item, eye, basis, nil, currentContourDrawCommon, node, node.currentDrawImport())
	if err != nil {
		return nil, err
	}
	row := &CurrentRigidDrawObservation{currentDrawObservation: out, commonContour: true}
	s.captureOrdinaryShaderRoleRow(CurrentOrdinaryShaderRoleRow{Rigid: row})
	return row, nil
}

func (b CurrentGeometryDataDrawBorrow) CommonContourAllocation() (*CurrentGeometryAllocation, error) {
	if err := b.Admit(); err != nil {
		return nil, err
	}
	d := b.data
	if !d.current.commonContour || !d.private || d.source != nil || d.sourceRecord != -1 ||
		d.allocation == nil || !d.current.loaded || d.value == nil ||
		(d.current.kind != "NiTriShapeData" && d.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("common contour allocation lacks its sealed physical Data constructor")
	}
	if d.ModifiedStreams() {
		return nil, unsupportedCurrent("common contour draw does not admit modified streams")
	}
	return d.allocation, nil
}

func (o *CurrentRigidDrawObservation) CommonContourAllocation() (*CurrentGeometryAllocation, error) {
	if !o.IsCommonContour() {
		return nil, unsupportedCurrent("common contour allocation requires its immutable capture")
	}
	if err := o.GeometryBorrow().Admit(); err != nil {
		return nil, err
	}
	borrow, err := o.DataBorrow()
	if err != nil {
		return nil, err
	}
	allocation, err := borrow.CommonContourAllocation()
	if err != nil {
		return nil, err
	}
	frozen := o.shape.currentData
	if frozen == nil || !frozen.snapshot || frozen.rendererSource != borrow.data ||
		frozen.allocation != allocation || !frozen.private || frozen.ModifiedStreams() {
		return nil, unsupportedCurrent("common contour capture lost its unchanged physical Data observation")
	}
	return allocation, nil
}

func (o *CurrentRigidDrawObservation) PrepareCommonContour(renderer ContourType1Renderer) (ContourType1Resident, error) {
	if !o.IsCommonContour() || o.IsPlotContour() {
		return nil, unsupportedCurrent("common contour allocation requires its immutable capture")
	}
	return o.prepareContourType1(renderer)
}

func (o *CurrentRigidDrawObservation) PreparePlotContour(renderer ContourType1Renderer) (ContourType1Resident, error) {
	if !o.IsPlotContour() || o.IsCommonContour() {
		return nil, unsupportedCurrent("Plot contour allocation requires its completed immutable capture")
	}
	return o.prepareContourType1(renderer)
}

func (o *CurrentRigidDrawObservation) PrepareContourType1(renderer ContourType1Renderer) (ContourType1Resident, error) {
	if o.IsProjectedCommonContour() {
		return o.prepareProjectedCommonContour(renderer)
	}
	return o.prepareContourType1(renderer)
}

func (o *CurrentRigidDrawObservation) prepareContourType1(renderer ContourType1Renderer) (ContourType1Resident, error) {
	if _, err := o.ContourType1Allocation(); err != nil {
		return nil, err
	}
	if renderer == nil {
		return nil, errors.New("contour draw lacks its actual Type1 renderer")
	}
	borrow, _ := o.DataBorrow()
	physical := borrow.data
	frozen := o.shape.currentData.Value()
	word := physical.consistency()
	if word&0xf000 != 0 && word&0xf000 != 0x4000 {
		return nil, unsupportedCurrent("contour draw has an unqualified Type1 consistency family")
	}
	if o.IsPlotContour() && word&0xf000 != 0x4000 {
		return nil, unsupportedCurrent("Plot contour draw lost its completed initial consistency family")
	}
	old, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	var resident ContourType1Resident
	if old == nil {
		if o.IsPlotContour() {
			if word != 0x4001 || frozen.ConsistencyType != 0x4001 {
				return nil, unsupportedCurrent("Plot contour cold draw requires its completed initial4001 input")
			}
		} else if word&0x0fff != 0 || frozen.ConsistencyType&0x0fff != 0 {
			return nil, unsupportedCurrent("common contour cold draw requires its unchanged constructor")
		}
		resident, err = constructCurrentType1(borrow, frozen, renderer, o.attachContourType1RendererData)
		if err != nil {
			return resident, err
		}
	} else {
		var ok bool
		resident, ok = old.(ContourType1Resident)
		if !ok {
			return nil, unsupportedCurrent("contour draw reached another physical Data descriptor")
		}
	}
	return completeCurrentType1(borrow, frozen, resident, func() error {
		_, err := o.ContourType1Allocation()
		return err
	})
}

func (o *CurrentRigidDrawObservation) attachContourType1RendererData(resident GeometryResident) error {
	if _, err := o.ContourType1Allocation(); err != nil {
		return err
	}
	b, _ := o.DataBorrow()
	d := b.data
	d.lockRendererData()
	defer d.unlockRendererData()
	if err := b.Admit(); err != nil {
		return err
	}
	if d.ModifiedStreams() {
		return unsupportedCurrent("contour draw does not admit modified streams")
	}
	if err := b.attachType1RendererDataLocked(resident); err != nil {
		return err
	}
	d.current.rendererContourType1 = true
	return nil
}

func (d *CurrentGeometryData) ClearCommonContourRendererDataAfterRetirement() error {
	if err := d.CheckRendererRetirement(); err != nil {
		return err
	}
	if !d.current.commonContour || !d.private || d.sourceRecord != -1 {
		return unsupportedCurrent("Type1 contour renderer clear lacks its common physical Data")
	}
	return d.clearRendererDataAtRetirement()
}

func (d *CurrentGeometryData) ClearContourType1RendererDataAfterRetirement() error {
	if err := d.CheckRendererRetirement(); err != nil {
		return err
	}
	if !d.current.rendererContourType1 || !d.private || d.source != nil || d.sourceRecord != -1 {
		return unsupportedCurrent("contour Type1 renderer clear lacks its actual descriptor classification")
	}
	return d.clearRendererDataAtRetirement()
}
