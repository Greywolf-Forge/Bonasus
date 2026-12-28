// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func (a *currentControllerBank) sampleManagedSingle(id int32, producer *currentManagedController) error {
	return a.sampleManagedSingleState(id, producer, false)
}

func (a *currentControllerBank) sampleManagedSingleState(id int32, producer *currentManagedController, snapshot bool) error {
	state, err := a.managedSingleState(id)
	if err != nil {
		return err
	}
	state.scaled = currentBlendUnset
	kind := a.controllerKind(id)
	if c := producer.physical; kind == "NiTransformController" && c != nil &&
		c.input == nil && c.scalar == nil && c.singleBlend == nil {
		return nil
	}
	if len(producer.targets) != 1 || producer.targets[0].blend == nil {
		return errors.New("managed CURRENT single lacks its typed blend")
	}
	blend := producer.targets[0].blend
	if c := producer.physical; c != nil {
		if c.singleBlend != blend || blend.life == nil || blend.life.terminal {
			return unsupportedCurrent("physical Single visit lost its owning typed Blend")
		}
		if snapshot {
			if err := requireSnapshotSingleBlend(c, blend); err != nil {
				return err
			}
		}
	}
	targetAV := func() (*plotCurrentAV, error) {
		if snapshot {
			return a.snapshotSingleAVTarget(producer)
		}
		return a.singleAVTarget(id, producer)
	}
	if kind == "NiTransformController" {
		raw, valid, err := blend.sampleTransform(state.scaled, func(input *trackBinding, at float32) (KFTransform, bool, error) {
			if snapshot {
				if err := a.requireSnapshotSingleTransform(input); err != nil {
					return currentBlendInvalidTransform(), false, err
				}
			}
			return a.sampleSequenceTransform(input, at, producer.targets[0].object)
		})
		if err != nil || !valid {
			return err
		}

		var node *plotCurrentAV
		for component := 0; component < 3; component++ {
			value := currentBlendInvalidTransform()
			switch component {
			case 0:
				if raw.Translation[0] == currentBlendUnset {
					continue
				}
				value.Translation = raw.Translation
			case 1:
				if raw.Rotation[1] == currentBlendUnset {
					continue
				}
				value.Rotation = raw.Rotation
			case 2:
				if raw.Scale == currentBlendUnset {
					continue
				}
				value.Scale = raw.Scale
			}
			if node == nil {
				node, err = targetAV()
				if err != nil {
					return err
				}
			}

			pose := PoseNode{Local: rawPlotTransform(node.local)}
			if err = applyRawTransform(&pose, value); err != nil {
				return err
			}
			node.local = cityTRS(&pose.Local)
		}
		return nil
	}
	if kind == "NiVisController" {
		value, valid, err := blend.sampleBool(state.scaled, func(input *trackBinding, at float32) (byte, bool, error) {
			if snapshot {
				if err := a.requireSnapshotSingleBool(input); err != nil {
					return 0, false, err
				}
			}
			return a.sampleSequenceBool(input, at)
		})
		if err != nil || !valid {
			return err
		}
		node, err := targetAV()
		if err != nil {
			return err
		}
		node.flags &^= 1
		if value == 0 {
			node.flags |= 1
		}
		return nil
	}
	value, valid, err := blend.sampleFloat(state.scaled, func(input *trackBinding, at float32) (float32, bool, error) {
		if snapshot {
			if err := a.requireSnapshotSingleFloat(input); err != nil {
				return 0, false, err
			}
		}
		return a.sampleSequenceFloat(input, at)
	})
	if err != nil || !valid {
		return err
	}
	if snapshot {
		if ref := producer.physical.propertySnapshot; ref != nil {
			if _, err := snapshotMaterialTarget(ref, a.origin.tree); err != nil {
				return err
			}
			return ref.origin.controls.writeCurrentMaterialAlpha(ref.record, value)
		}
		if producer.physical.target == nil {
			return unsupportedCurrent("snapshot Alpha requires its copied actual Property target")
		}
	} else if c := producer.physical; c != nil {
		if property := c.propertyTarget; property != nil {
			if property.terminal || property.kind != "NiMaterialProperty" || property.material == nil {
				return unsupportedCurrent("physical Alpha reached an unqualified property target")
			}
			if a.origin.controls != nil && a.origin.controls.Pose != nil {
				for owner, material := range a.origin.controls.Pose.materials {
					if material == property.material {
						return a.origin.controls.writeSampledCurrentMaterialAlpha(owner, value)
					}
				}
			}
			return unsupportedCurrent("physical Alpha target is outside its existing Material bank")
		}
	} else {
		owner, err := a.singleOwner(id)
		if err != nil {
			return err
		}
		records := a.origin.rig.geometry.Walk.Records
		if owner >= 0 && owner < len(records) && records[owner].Type == "NiMaterialProperty" {
			return a.origin.controls.writeCurrentMaterialAlpha(int32(owner), value)
		}
	}
	node, err := targetAV()
	if err != nil {
		return err
	}

	node.local.Translation[0] = math.Float32frombits(math.Float32bits(node.local.Translation[0]) + 1)
	node.local.Rotation[8] = value
	return nil
}
