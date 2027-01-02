// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type CurrentModelMetadata struct {
	state       PlotMetadata
	attachments []CurrentAttachment
}

type CurrentModelMetadataCall struct {
	Tree        *CurrentTree
	WalkRoot    int
	CurrentRoot func() int
	Assets      *CurrentAssets
	Attach      *CurrentAttachServices

	InitializeContourRecord func(CurrentContourRecordInitialization) error
}

func (c CurrentModelMetadataCall) manager() error {
	if c.Assets == nil || c.Assets.catalog == nil || c.Assets.issuer == nil || c.Assets.clock == nil {
		return unsupportedCurrent("model metadata requires the active asset manager")
	}
	return nil
}

func (c CurrentModelMetadataCall) prepare(root int, parents bool) error {
	if err := c.Tree.PrepareUnitProperties(root); err != nil {
		return err
	}
	if err := c.Tree.RefreshLightScopes(root); err != nil {
		return err
	}
	op := CurrentUpdate{VisitHidden: true, Controllers: true}
	if parents {
		return c.Tree.UpdateAndParents(root, op)
	}
	return c.Tree.Update(root, op)
}

func (m *CurrentModelMetadata) Complete(c CurrentModelMetadataCall) error {
	if m == nil {
		return errors.New("common model metadata lacks its physical owner")
	}
	needed, err := currentModelMetadataNeeded(c.Tree, c.WalkRoot, 15)
	if err != nil || !needed {
		return err
	}

	m.ClearCutTrees()
	m.ClearContourGeometry()
	m.ClearNodes()
	clear(m.attachments)
	m.attachments = nil
	m.state.CurrentTree, m.state.phase, m.state.diagnostics = c.Tree, 0, nil

	m.state.source = nil
	if err := c.manager(); err != nil {
		return err
	}
	if c.CurrentRoot == nil {
		return errors.New("common metadata lacks its physical model root receiver")
	}

	if root := c.CurrentRoot(); root >= 0 {
		if err := c.prepare(root, false); err != nil {
			return err
		}
	}
	var initializeContourRecord func(*CurrentContourRecordState) error
	if c.InitializeContourRecord != nil {
		initializeContourRecord = func(record *CurrentContourRecordState) error {
			return initializeCurrentContourRecord(record, c.InitializeContourRecord)
		}
	}
	pending, err := m.state.registerMetadata(c.WalkRoot, currentMetadataWalk{
		root: c.WalkRoot, mask: 15, common: true,
		initializeContourRecord: initializeContourRecord,
		kind:                    func() (uint32, error) { return 1, nil },
		attach:                  c.Attach, attachRoot: c.CurrentRoot, attachments: &m.attachments,
		prepare: func(parent int) error {
			if err := c.manager(); err != nil {
				return err
			}
			return c.prepare(parent, true)
		},
		reference: func() (float32, error) {
			root := c.CurrentRoot()
			if root < 0 {
				return 0, unsupportedCurrent("common contour reference reached missing model+70 Local transform")
			}
			local, err := c.Tree.Local(root)
			return local.Translation[2], err
		},
	})
	if err != nil {
		return err
	}
	if pending != "" {
		return unsupportedCurrent("%s", pending)
	}
	return nil
}

func (m *CurrentModelMetadata) BorrowAttachments() []CurrentAttachment {
	if m == nil {
		return nil
	}
	return m.attachments
}

func (m *CurrentModelMetadata) Diagnostics() []string {
	return slices.Clone(m.state.diagnostics)
}

func (m *CurrentModelMetadata) CutTrees() *PlotCutRegistration {
	if m == nil {
		return nil
	}
	return m.state.CutTrees()
}

func (m *CurrentModelMetadata) HasContourGeometry() bool {
	return m != nil && m.state.contours != nil
}

func (m *CurrentModelMetadata) HasNodes() bool {
	return m != nil && m.state.aligned != nil
}

func (m *CurrentModelMetadata) AdvanceNodes(tree *CurrentTree, currentRoot func() int, sample CurrentTerrainSample) error {
	if !m.HasNodes() {
		return nil
	}
	if tree == nil || m.state.CurrentTree != tree {
		return errors.New("common contour nodes belong to another CURRENT tree")
	}
	if err := m.state.alignCurrent(tree, sample); err != nil {
		return err
	}
	if currentRoot == nil {
		return errors.New("common contour nodes lack the late physical model root")
	}
	return tree.Update(currentRoot(), CurrentUpdate{VisitHidden: true, Controllers: false})
}

func currentModelMetadataNeeded(tree *CurrentTree, root int, mask uint32) (bool, error) {
	if tree == nil {
		return false, errors.New("common model metadata lacks its CURRENT tree")
	}
	any, err := tree.ExtraData(root, "HasAnything")
	if err != nil || any == nil {
		return false, err
	}
	for _, row := range []struct {
		bit  uint32
		name string
	}{{1, "HasCut"}, {2, "HasContourGeometry"}, {4, "HasContourNode"}, {8, "HasAttach"}, {0, "HasRiver"}} {
		if row.bit != 0 && mask&row.bit == 0 {
			continue
		}
		marker, err := tree.ExtraData(root, row.name)
		if err != nil || marker != nil {
			return marker != nil, err
		}
	}
	return false, nil
}

func (m *CurrentModelMetadata) RetireBuffers() {
	if m == nil {
		return
	}
	m.ClearCutTrees()
	m.ClearNodes()
	m.ClearContourGeometry()
	clear(m.attachments)
	m.attachments = nil
	m.state.CurrentTree = nil
}
