// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (b *volumeBirth) prepareMesh(data *ParticleData, p *nap.NIFMeshEmitter, at float32, offsets []float32, system lsystem.DefinitionTransform, c *graphicscrt.Cursor, count uint16, slot func(uint16) (*meshBirthGeometry, error)) error {
	return b.prepareEmitter(data, &p.NIFEmitterParameters, at, offsets, c, func(position, velocity *[3]float32) error {
		return b.meshPosition(c, p, count, slot, system, position, velocity)
	})
}
