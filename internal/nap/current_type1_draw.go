// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentType1Renderer interface {
	NewContourType1(*CurrentGeometryData, CurrentGeometryDataDrawBorrow) (CurrentType1Resident, error)
}

type CurrentType1Resident interface {
	GeometryResident
	AttachContourType1(header uint32) error
	ContourType1Valid() (bool, error)
	CompleteContourType1(frozen NIFTriShapeDataRaw, dirty uint16) error
}

type ContourType1Renderer = CurrentType1Renderer
type ContourType1Resident = CurrentType1Resident

func constructCurrentType1(borrow CurrentGeometryDataDrawBorrow, value NIFTriShapeDataRaw, renderer CurrentType1Renderer, store func(GeometryResident) error) (CurrentType1Resident, error) {
	resident, err := renderer.NewContourType1(borrow.data, borrow)
	if err != nil {
		return resident, err
	}
	if resident == nil {
		return nil, errors.New("Type1 allocator returned no actual descriptor")
	}
	if err = store(resident); err != nil {
		return resident, err
	}
	header := uint32(value.DataFlags&0x3f) << 24
	if value.Normals != nil {
		header |= 0x00800000
	}
	if value.VertexColors != nil {
		header |= 0x00400000
	}
	if err = resident.AttachContourType1(header); err != nil {
		return resident, err
	}
	return resident, nil
}

func completeCurrentType1(borrow CurrentGeometryDataDrawBorrow, frozen NIFTriShapeDataRaw, resident CurrentType1Resident, admit func() error) (CurrentType1Resident, error) {
	physical := borrow.data
	valid, err := resident.ContourType1Valid()
	if err != nil {
		return resident, err
	}
	word := physical.consistency()
	if valid && word&0xf000 == 0x4000 {

		return resident, nil
	}
	dirty := word & 0x0fff
	if !valid {
		dirty = 0x0fff
	} else if dirty != 0 {
		return resident, unsupportedCurrent("Type1 warm draw does not admit dirty stream updates")
	}
	if dirty != 0 {
		if err = resident.CompleteContourType1(frozen, dirty); err != nil {
			return resident, err
		}
	}
	if !resident.GeometryReady() {
		return resident, unsupportedCurrent("Type1 has not completed its native queue")
	}
	if err = admit(); err != nil {
		return resident, err
	}
	physical.maskConsistency(0xf000, 0)
	return resident, nil
}
