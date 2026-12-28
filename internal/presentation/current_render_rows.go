// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type currentRenderRows struct {
	rows          []ordinaryRenderRow
	tail          error
	failedItem    nap.CurrentDrawObject
	hasFailedItem bool
}

type ordinaryRenderRow struct {
	rigid          *nap.CurrentRigidDrawObservation
	skinCPU        *nap.CurrentSkinCPUDrawObservation
	namedSkin      *nap.CurrentNamedSkinDrawObservation
	namedRigid     *nap.CurrentNamedRigidDrawObservation
	legacyParticle *nap.CurrentLegacyParticleDrawObservation
	particle       *nap.CurrentParticleDrawObservation
	generated      *nap.CurrentGeneratedGeometryDrawObservation
}

func (p *currentRenderRows) Len() int { return len(p.rows) }
func (p *currentRenderRows) Row(index int) *nap.CurrentRigidDrawObservation {
	return p.rows[index].rigid
}

func (p *currentRenderRows) OrderedRow(index int) (*nap.CurrentRigidDrawObservation, *nap.CurrentSkinCPUDrawObservation, *nap.CurrentNamedSkinDrawObservation) {
	row := p.rows[index]
	return row.rigid, row.skinCPU, row.namedSkin
}

func (p *currentRenderRows) LegacyParticleRow(index int) *nap.CurrentLegacyParticleDrawObservation {
	return p.rows[index].legacyParticle
}

func (p *currentRenderRows) ParticleRow(index int) *nap.CurrentParticleDrawObservation {
	return p.rows[index].particle
}

func (p *currentRenderRows) NamedRigidRow(index int) *nap.CurrentNamedRigidDrawObservation {
	return p.rows[index].namedRigid
}

func (p *currentRenderRows) GeneratedGeometryRow(index int) *nap.CurrentGeneratedGeometryDrawObservation {
	return p.rows[index].generated
}

func (p *currentRenderRows) TailError() error { return p.tail }
func (p *currentRenderRows) FailedOccurrence() (nap.CurrentDrawObject, bool) {
	return p.failedItem, p.hasFailedItem
}
