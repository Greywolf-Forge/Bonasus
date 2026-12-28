//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import "bonasusx5/internal/nap"

var _ nap.GeometryDrawRetirementBackend = (*GeometryResidency)(nil)
var _ nap.GeometryDataRetirementBackend = (*GeometryResidency)(nil)
var _ nap.ParticleDataRetirementBackend = (*GeometryResidency)(nil)

func (p *GeometryResidency) RetireGeometryData(data *nap.CurrentGeometryData) error {
	if err := p.check(); err != nil {
		return err
	}
	held, err := data.RendererDataForRetirement()
	if err != nil {
		return err
	}
	if contour, ok := held.(*residentGeometry); ok && contour.contourData != nil {
		return p.retireContourType1Geometry(data, contour)
	}
	if particle, ok := held.(*residentParticleData); ok {
		if !particle.borrow.IsNull() || particle.legacyBorrow.IsNull() || !particle.legacyBorrow.NamesPhysicalData(data) {
			return &nap.UnsupportedCurrent{Operation: "legacy particle retirement changed its physical Data owner"}
		}
		key := particle.key()
		switch {
		case particle.pool == p && particle.requested == nil:
			if p.particleDataResidents[key] != particle {
				return &nap.UnsupportedCurrent{Operation: "legacy particle retirement lost its attached Type2 descriptor"}
			}
		case particle.pool == nil && particle.requested == p:

			if p.particleDataResidents[key] != nil || len(particle.slots) != 0 || particle.GeometryReady() {
				return &nap.UnsupportedCurrent{Operation: "unattached legacy particle descriptor owns unexpected resources"}
			}
		default:
			return &nap.UnsupportedCurrent{Operation: "legacy particle retirement belongs to another renderer pool"}
		}
		particle.close()
		if err = data.ClearRendererDataAfterRetirement(); err != nil {
			return err
		}
		delete(p.particleDataResidents, key)
		return nil
	}
	if generated, ok := held.(*residentGeneratedData); ok {
		if generated.pool != p || p.generatedDataResidents[generated.borrow] != generated {
			return &nap.UnsupportedCurrent{Operation: "generated Data retirement lacks its attached physical descriptor"}
		}
		generated.close()
		if generated.type1 {
			err = data.ClearType1RendererDataAfterRetirement()
		} else {
			err = data.ClearRendererDataAfterRetirement()
		}
		if err != nil {
			return err
		}
		delete(p.generatedDataResidents, generated.borrow)
		return nil
	}
	if skin, ok := held.(*residentSkinCPUStream); ok {
		if skin.pool != p || p.skinCPUDataResidents[skin.borrow] != skin {
			return &nap.UnsupportedCurrent{Operation: "warm CPU Skin Data retirement lacks its attached Type2 descriptor"}
		}
		skin.close()
		if err = data.ClearRendererDataAfterRetirement(); err != nil {
			return err
		}
		delete(p.skinCPUDataResidents, skin.borrow)
		return nil
	}
	if held == nil {
		if p.resources[data] != nil {
			return &nap.UnsupportedCurrent{Operation: "cold GeometryData retirement contradicts an attached renderer descriptor"}
		}
		return nap.RetireUnresidentGeometryData(data)
	}
	r, ok := held.(*residentGeometry)
	if !ok || r.pool != p || p.resources[data] != r ||
		(!r.contourClosed && r.native == nil) || (r.contourClosed && r.native != nil) {
		return &nap.UnsupportedCurrent{Operation: "warm GeometryData retirement lacks this renderer's attached physical descriptor"}
	}

	if !r.contourClosed {
		r.ready.Store(false)
		p.discardPending(r)
		C.x5_unit_mesh_data_drop(r.native)
		r.native = nil
		r.contourClosed = true
	}
	if err := data.ClearType1RendererDataAfterRetirement(); err != nil {
		return err
	}
	delete(p.resources, data)
	r.pool = nil
	return nil
}

func (p *GeometryResidency) retireContourType1Geometry(data *nap.CurrentGeometryData, r *residentGeometry) error {
	if r.contourData != data || r.contourAllocation == nil || r.contourBorrow.IsNull() {
		return &nap.UnsupportedCurrent{Operation: "contour Type1 retirement changed its physical Data identity"}
	}
	attached := r.pool == p && r.contourRequested == nil && p.resources[data] == r
	beforePool := r.pool == nil && r.contourRequested == p && p.resources[data] == nil
	if !attached && !beforePool {
		return &nap.UnsupportedCurrent{Operation: "contour Type1 retirement lacks its requested or attached descriptor"}
	}
	if beforePool && r.native != nil {
		return &nap.UnsupportedCurrent{Operation: "contour Type1 native holder preceded its pool attachment"}
	}
	if !r.contourClosed {
		r.ready.Store(false)
		p.discardPending(r)
		if r.native != nil {
			C.x5_unit_mesh_data_drop(r.native)
			r.native = nil
		}
		r.contourClosed = true
	}
	if err := data.ClearType1RendererDataAfterRetirement(); err != nil {
		return err
	}
	if attached {
		delete(p.resources, data)
	}
	r.pool, r.contourRequested = nil, nil
	return nil
}

func (p *GeometryResidency) RetireParticleData(data nap.CurrentParticleDataReference) error {
	if err := p.check(); err != nil {
		return err
	}
	held, err := data.RendererDataForRetirement()
	if err != nil {
		return err
	}
	if held == nil {
		if err := nap.RetireUnresidentParticleData(data); err != nil {
			return err
		}
		return data.ClearRendererDataAfterRetirement()
	}
	r, ok := held.(*residentParticleData)
	if !ok || r.pool != p || r.requested != nil || r.borrow.IsNull() || !r.legacyBorrow.IsNull() || p.particleDataResidents[r.key()] != r {
		return &nap.UnsupportedCurrent{Operation: "warm ParticleData retirement lacks this renderer's attached physical descriptor"}
	}
	r.close()
	if err := data.ClearRendererDataAfterRetirement(); err != nil {
		return err
	}
	delete(p.particleDataResidents, r.key())
	return nil
}

func (p *GeometryResidency) RetireCurrentGeometryDraw(draw nap.CurrentGeometryDrawBorrow) error {
	if err := p.check(); err != nil {
		return err
	}
	return draw.BeginRendererRetirement()
}
