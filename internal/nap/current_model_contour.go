// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentModelContourCall struct {
	CurrentModelMetadataCall

	InitializeContourRecord func(CurrentContourRecordInitialization) error
}

type CurrentContourRecordState struct {
	ZOffset float32
	Word0C  uint32
	Byte10  uint8
	Byte11  uint8
	Byte12  uint8
	Byte13  uint8
}

type CurrentContourRecordInitialization struct {
	scope *currentContourRecordInitializationScope
}

type currentContourRecordInitializationScope struct {
	record *CurrentContourRecordState
}

func (b CurrentContourRecordInitialization) record() (*CurrentContourRecordState, error) {
	if b.scope == nil || b.scope.record == nil {
		return nil, unsupportedCurrent("contour record initialization is outside its actual model+C0 call")
	}
	return b.scope.record, nil
}

func (b CurrentContourRecordInitialization) State() (CurrentContourRecordState, error) {
	r, err := b.record()
	if err != nil {
		return CurrentContourRecordState{}, err
	}
	return *r, nil
}

func (b CurrentContourRecordInitialization) SetZOffset(value float32) error {
	r, err := b.record()
	if err != nil {
		return err
	}
	r.ZOffset = value
	return nil
}

func (b CurrentContourRecordInitialization) SetByte11(value uint8) error {
	r, err := b.record()
	if err != nil {
		return err
	}
	r.Byte11 = value
	return nil
}

func (b CurrentContourRecordInitialization) SetByte12(value uint8) error {
	r, err := b.record()
	if err != nil {
		return err
	}
	r.Byte12 = value
	return nil
}

func (c CurrentModelContourCall) initializeContourRecord(record *CurrentContourRecordState) error {
	if c.InitializeContourRecord == nil {
		return unsupportedCurrent("direct contour reached model+C0 without its actual record initializer")
	}
	return initializeCurrentContourRecord(record, c.InitializeContourRecord)
}

func initializeCurrentContourRecord(record *CurrentContourRecordState, initialize func(CurrentContourRecordInitialization) error) error {
	scope := &currentContourRecordInitializationScope{record: record}
	defer func() { scope.record = nil }()
	return initialize(CurrentContourRecordInitialization{scope: scope})
}

func (m *CurrentModelMetadata) ReplaceContourGeometry(c CurrentModelContourCall, raw *CurrentAVReference, useZ bool) error {
	if m == nil {
		return errors.New("direct contour lacks its physical metadata owner")
	}
	if raw == nil || raw.IsNull() {
		return nil
	}
	tree, object, err := raw.Resolve()
	if err != nil {
		return err
	}
	if c.Tree == nil || c.Tree != tree {
		return errors.New("direct contour argument belongs to another CURRENT tree")
	}
	if m.state.CurrentTree != nil && m.state.CurrentTree != tree {
		return errors.New("direct contour metadata belongs to another CURRENT tree")
	}
	m.state.CurrentTree = tree
	top := raw.node
	_, pending, err := m.state.replaceGeometryWith(object, useZ, currentMetadataWalk{
		root: object, common: true,
		prepare: func(parent int) error {
			if err := c.manager(); err != nil {
				return err
			}
			return c.prepare(parent, true)
		},
		publish: func(previous, replacement *plotCurrentAV) {
			if previous == top {

				*raw = CurrentAVReference{node: replacement}
			}
		},
		reference: func() (float32, error) {
			if c.CurrentRoot == nil {
				return 0, unsupportedCurrent("direct contour lacks its late physical model root receiver")
			}
			root := c.CurrentRoot()
			if root < 0 {
				return 0, unsupportedCurrent("common contour reference reached missing model+70 Local transform")
			}
			local, err := tree.Local(root)
			return local.Translation[2], err
		},
		initializeContourRecord: c.initializeContourRecord,
	})
	if err != nil {
		return err
	}
	if pending != "" {
		return unsupportedCurrent("%s", pending)
	}
	return nil
}
