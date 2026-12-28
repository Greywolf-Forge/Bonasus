// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type CurrentSourceCaller uint8

const (
	CurrentSourceCallerDefault CurrentSourceCaller = iota

	CurrentSourceCallerFirstNode
)

var ErrCurrentSourceRootNil = errors.New("CURRENT source caller returned NULL root")

func (c CurrentSourceCaller) Validate() error {
	if c != CurrentSourceCallerDefault && c != CurrentSourceCallerFirstNode {
		return fmt.Errorf("unknown CURRENT source caller %d", c)
	}
	return nil
}

func (c CurrentSourceCaller) selectRootRecord(rig *Rig) (int, error) {
	if err := c.Validate(); err != nil {
		return -1, err
	}
	if rig == nil || rig.geometry == nil {
		return -1, errors.New("CURRENT import has no source rig")
	}
	walk := &rig.geometry.Walk
	if c == CurrentSourceCallerDefault {
		if len(walk.Roots) != 1 {
			return -1, unsupportedCurrent("CURRENT import requires one NIF root; source has %d", len(walk.Roots))
		}
		return int(walk.Roots[0].Value), nil
	}

	if len(walk.Roots) == 0 {
		return -1, unsupportedCurrent("scene stream has no root slot")
	}
	record := int(walk.Roots[0].Value)
	if record == -1 {
		return -1, fmt.Errorf("%w: first scene root is null", ErrCurrentSourceRootNil)
	}
	if record < 0 || record >= len(walk.Records) {
		return -1, errors.New("invalid reference to first scene root")
	}
	node, err := currentSourceNiNode(&walk.Records[record])
	if err != nil {
		return -1, err
	}
	if !node {
		return -1, fmt.Errorf("%w: first scene root #%d (%s) is not a NiNode", ErrCurrentSourceRootNil, record, walk.Records[record].Type)
	}
	return record, nil
}

func currentSourceNiNode(record *NIFRecordRange) (bool, error) {
	switch record.Type {
	case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiSwitchNode", "NiLODNode", "FxWidget", "FxButton", "FxRadioButton":
		return true, nil
	case "NiCamera", "NiTriShape", "NiTriStrips", "NiPointLight", "NiTextureEffect", "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleMeshes":
		return false, nil
	default:
		if record.Local == nil {

			return false, nil
		}
		return false, unsupportedCurrent("cannot identify scene root of type %s", record.Type)
	}
}
