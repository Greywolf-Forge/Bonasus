// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type entityModelMetadata struct{ metadata nap.CurrentModelMetadata }

func (m *entityModelMetadata) entityModelCutRecords() *nap.PlotCutRegistration {
	return m.metadata.CutTrees()
}

func (m *entityModelMetadata) completeModelMetadata(call nap.CurrentModelMetadataCall) error {
	if m == nil {
		return errors.New("common model metadata lacks its physical owner")
	}
	return m.metadata.Complete(call)
}

func (m *entityModelMetadata) advanceModelMetadata(tree *nap.CurrentTree, currentRoot func() int, sample nap.CurrentTerrainSample) error {
	return m.metadata.AdvanceNodes(tree, currentRoot, sample)
}
