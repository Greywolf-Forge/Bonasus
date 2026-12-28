// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
)

func (p *particleDataPayload) CaptureParticleDrawStreams(reference nap.CurrentParticleDataReference) (nap.CurrentParticleDrawStreams, error) {
	data, err := borrowCurrentParticleData(reference)
	if err != nil {
		return nap.CurrentParticleDrawStreams{}, err
	}
	if p == nil || p.data != data || data.physicalPayload != p {
		return nap.CurrentParticleDrawStreams{}, errors.New("particle DRAW payload differs from its actual Data allocation")
	}
	return data.captureParticleDrawStreams(), nil
}

func (e *ParticleInstance) CapturePlotParticleStreams(tree *nap.CurrentTree, item nap.CurrentDrawObject, borrow nap.CurrentParticleDataDrawBorrow) (nap.CurrentParticleDrawStreams, error) {
	if e == nil || !e.snapshotValues || !item.Particle || item.LegacyParticle || borrow.IsNull() {
		return nap.CurrentParticleDrawStreams{}, errors.New("Plot particle DRAW lacks its copied System and physical Data")
	}
	view, err := CurrentParticleDrawObject(tree, item.View, item.Object)
	if err != nil {
		return nap.CurrentParticleDrawStreams{}, err
	}
	if view.parent != e || view.Current.DrawBorrow() != borrow {
		return nap.CurrentParticleDrawStreams{}, errors.New("Plot particle DRAW changed its System or physical Data")
	}
	if view.Current.Active == 0 {
		return nap.CurrentParticleDrawStreams{}, nil
	}
	return view.Current.captureParticleDrawStreams(), nil
}

func (data *ParticleData) captureParticleDrawStreams() nap.CurrentParticleDrawStreams {
	return nap.CurrentParticleDrawStreams{
		Active: data.Active, Mesh: data.mesh != nil,
		Positions: slices.Clone(data.Positions), Colors: slices.Clone(data.Colors),
		Radii: slices.Clone(data.Radii), Sizes: slices.Clone(data.Sizes),
		Angles: slices.Clone(data.Angles),
	}
}

var _ nap.CurrentParticleDrawMembers = (*particleDataPayload)(nil)
