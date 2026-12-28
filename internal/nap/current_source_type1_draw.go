// SPDX-License-Identifier: MIT
package nap

func (b CurrentGeometryDataDrawBorrow) SourceType1Allocation() (*CurrentGeometryAllocation, error) {
	if err := b.Admit(); err != nil {
		return nil, err
	}
	d := b.data
	if !d.current.loaded || d.sourceRecord < 0 || !d.hasValue() ||
		(d.current.kind != "NiTriShapeData" && d.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("SOURCE Type1 requires its loaded physical triangle Data")
	}
	allocation, err := d.StaticSourceAllocation()
	if err != nil {
		return nil, err
	}
	if d.consistency()&0xf000 == 0x8000 {
		return nil, unsupportedCurrent("SOURCE high8000 requires its actual Type2 receiver")
	}
	return allocation, nil
}

func (e CurrentGeometryTextureExecution) ConstructCurrentSourceType1(renderer CurrentType1Renderer, capabilities func() (SkinRendererCapabilities, error)) (GeometryResident, error) {
	if err := e.check(); err != nil {
		return nil, err
	}
	s := e.state
	node := s.node
	if node.effectSnapshot || node.replaced || node.origin == nil || node.geometry == nil ||
		node.geometry.data == nil || node.shape == nil || node.shape.currentData != node.geometry.data {
		return nil, unsupportedCurrent("SOURCE Type1 prefix lacks its live physical Geometry/Data")
	}
	data := node.geometry.data
	if !data.hasValue() || data.Value().VertexCount == 0 {
		return nil, unsupportedCurrent("SOURCE Type1 prefix requires its reached nonempty Data")
	}

	hardware, err := s.role.tree.currentSkinHardwareWithCapabilities(s.role.object, capabilities, nil)
	if err != nil {
		return nil, err
	}
	skin, err := s.role.tree.GeometrySkin(s.role.object)
	if err != nil {
		return nil, err
	}
	if hardware || skin != nil || node.geometry.skin != nil {
		return nil, unsupportedCurrent("SOURCE Type1 named prefix requires actual NULL B8")
	}
	borrow, err := data.DrawBorrow()
	if err != nil {
		return nil, err
	}
	if _, err = borrow.SourceType1Allocation(); err != nil {
		return nil, err
	}
	old, err := borrow.RendererData()
	if err != nil || old != nil {
		return old, err
	}
	if renderer == nil {
		return nil, unsupportedCurrent("SOURCE Type1 cold prefix lacks its existing renderer")
	}
	return constructCurrentType1(borrow, data.Value(), renderer, func(resident GeometryResident) error {
		if err := e.check(); err != nil {
			return err
		}
		if node.geometry.data != data {
			return unsupportedCurrent("SOURCE Type1 constructor changed its physical Data")
		}
		if _, err := borrow.SourceType1Allocation(); err != nil {
			return err
		}
		return borrow.AttachType1RendererData(resident)
	})
}

func (o *CurrentNamedRigidDrawObservation) sourceType1DrawAllocation() (CurrentGeometryDataDrawBorrow, error) {
	if o == nil {
		return CurrentGeometryDataDrawBorrow{}, unsupportedCurrent("SOURCE Type1 completion requires its named rigid capture")
	}
	if err := o.GeometryBorrow().Admit(); err != nil {
		return CurrentGeometryDataDrawBorrow{}, err
	}
	borrow, err := o.DataBorrow()
	if err != nil {
		return borrow, err
	}
	allocation, err := borrow.SourceType1Allocation()
	if err != nil {
		return borrow, err
	}
	frozen := o.shape.currentData
	if frozen == nil || !frozen.snapshot || frozen.rendererSource != borrow.data ||
		frozen.allocation != allocation || frozen.private || frozen.source == nil || frozen.ModifiedStreams() {
		return borrow, unsupportedCurrent("SOURCE Type1 capture lost its immutable physical Data payload")
	}
	return borrow, nil
}

func (o *CurrentNamedRigidDrawObservation) CompleteCurrentSourceType1() (CurrentType1Resident, error) {
	borrow, err := o.sourceType1DrawAllocation()
	if err != nil {
		return nil, err
	}
	held, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	resident, ok := held.(CurrentType1Resident)
	if !ok || resident == nil {
		return nil, unsupportedCurrent("SOURCE Type1 completion lacks its reached physical descriptor")
	}
	return completeCurrentType1(borrow, o.shape.currentData.Value(), resident, func() error {
		_, err := o.sourceType1DrawAllocation()
		return err
	})
}
