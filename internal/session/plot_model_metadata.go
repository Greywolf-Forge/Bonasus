//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (b *entityBinding) entityModelCutRecords() *nap.PlotCutRegistration {
	if b == nil {
		return nil
	}
	switch b.Kind {
	case PlotParentEntity:
		return b.plotCurrent.EntityMetadata(terrain.PlotParentEntityBody).CutTrees()
	case PlotGroundEntity:
		return b.plotCurrent.EntityMetadata(terrain.PlotGroundEntityBody).CutTrees()
	default:
		return b.entityModelMetadata.entityModelCutRecords()
	}
}
