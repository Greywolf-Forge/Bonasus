//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type currentSourceType1Renderer struct{ pool *GeometryResidency }

var _ nap.CurrentType1Renderer = currentSourceType1Renderer{}

func (v currentSourceType1Renderer) NewContourType1(data *nap.CurrentGeometryData, borrow nap.CurrentGeometryDataDrawBorrow) (nap.CurrentType1Resident, error) {
	allocation, err := borrow.SourceType1Allocation()
	if err != nil {
		return nil, err
	}
	return newCurrentType1Resident(v.pool, data, borrow, allocation, true)
}

func completeCurrentSourceType1(row *nap.CurrentNamedRigidDrawObservation, pool *GeometryResidency, borrow nap.CurrentGeometryDataDrawBorrow, resident *residentGeometry) error {
	if row == nil || resident == nil || !resident.sourceType1 || resident.pool != pool ||
		!resident.contourBorrow.SameOwner(borrow) {
		return errors.New("SOURCE Type1 draw changed its attached physical descriptor")
	}
	shape := row.Shape()
	allocation, err := shape.CurrentGeometryData().StaticSourceAllocation()
	if err != nil {
		return err
	}
	if allocation != resident.contourAllocation {
		return errors.New("SOURCE Type1 draw changed its physical allocation")
	}
	if err := resident.checkContourType1(); err != nil {
		return err
	}
	held, err := row.CompleteCurrentSourceType1()
	if err != nil {
		return err
	}
	if held != resident {
		return errors.New("SOURCE Type1 completion replaced its existing descriptor")
	}
	return nil
}
