// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"errors"
	"fmt"
)

func (p *ParticleData) loadParticleArrayDefaults(process *ParticleProcess) error {
	source := p.Source
	if source.VersionCode == 0 {
		if source.Legacy && source.RotationsFlag != 0 {
			return errors.New("legacy particle conversion lacks its exact SOURCE version")
		}
		return nil
	}
	n := int(source.Geometry.VertexCount)
	if p.Radii == nil {
		p.Radii = make([]float32, n)
		radius := float32(1)
		if source.Old != nil && source.Old.Radius != nil {
			radius = *source.Old.Radius
		}
		for i := range p.Radii {
			p.Radii[i] = radius
		}
	}
	if p.Sizes == nil {
		p.Sizes = make([]float32, n)
		for i := range p.Sizes {
			p.Sizes[i] = 1
		}
	}
	if source.VersionCode < 0x0a030005 && p.Rotations != nil {
		p.Angles = make([]float32, n)
		p.Axes = make([]nap.NIFVec3, n)
		for i, q := range p.Rotations {
			angle, axis, err := loadLegacyParticleQuaternion(q, process)
			if err != nil {
				return fmt.Errorf("legacy particle quaternion capacity slot%d: %w", i, err)
			}
			p.Angles[i], p.Axes[i] = angle, axis
		}
		p.Rotations = nil
	}
	if source.VersionCode < 0x14000002 && p.Angles != nil {
		p.RotationSpeeds = make([]float32, n)
	}
	return nil
}

func loadLegacyParticleQuaternion(q [4]float32, process *ParticleProcess) (float32, nap.NIFVec3, error) {
	out, err := pc24.LegacyParticleAngleAxisFinite(q, func() (float32, error) {
		globals, known := process.Globals()
		if !known {
			return 0, errors.New("particle angle conversion requires initialized process constants")
		}
		return globals.Pi, nil
	})
	return out[0], nap.NIFVec3{X: out[1], Y: out[2], Z: out[3]}, err
}
