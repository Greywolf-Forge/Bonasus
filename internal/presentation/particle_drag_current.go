// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleDragCurrent struct {
	parameters                                             particleDragParameters
	object                                                 nap.CurrentAVReference
	observedObject                                         particleMeshRef
	observed                                               bool
	suffixIssue, objectReadIssue, objectIssue, targetIssue error
}

func newParticleDragCurrent(source *nap.NIFParticleDrag) *particleDragCurrent {
	d := &particleDragCurrent{parameters: particleDragParameters{
		axis: [3]float32{1, 0, 0}, percentage: math.Float32frombits(0x3d4ccccd),
		rangeLimit: math.MaxFloat32, falloff: math.MaxFloat32,
	}}
	if source != nil {
		d.parameters = particleDragParameters{axis: meshVector(source.Axis), percentage: source.Percentage, rangeLimit: source.Range, falloff: source.Falloff}
	}
	return d
}
func (d *particleDragCurrent) hasObject() bool {
	return d != nil && (!d.object.IsNull() || d.observed && d.observedObject.present)
}
func (d *particleDragCurrent) world(owner *ParticleInstance) (lsystem.DefinitionTransform, error) {
	if d.observed {
		if !d.observedObject.present {
			return lsystem.DefinitionTransform{}, errors.New("Drag observation has no Object")
		}
		return owner.World(d.observedObject.occurrence)
	}
	tree, object, err := d.object.Resolve()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return tree.World(object)
}

func (e *ParticleInstance) linkCurrentDrag(r *nap.NIFRecordRange) error {
	input, ok := e.modifierLinks.inputs[int32(r.Index)]
	if !ok || input.drag == nil || r.Modifier == nil || r.Modifier.Drag == nil {
		return errors.New("Drag Link lacks its loaded constructor")
	}
	object := r.Modifier.Drag.Object
	var ref nap.CurrentAVReference
	var err error
	if object != -1 {
		if e.sourceDataView != nil {
			ref, err = e.sourceDataView.AVForRecord(int(object))
		} else {
			var occurrence int
			occurrence, err = e.currentImport.RecordOccurrence(int(object))
			if err == nil {
				ref, err = e.currentImport.AVReference(occurrence)
			}
		}
		if err != nil {
			return err
		}
	}
	input.drag.object = ref
	return nil
}

func copyNativeDrag(input particleModifierNameInput) particleModifierNameInput {
	if input.drag != nil {
		copy := *input.drag
		copy.object = nap.CurrentAVReference{}
		copy.observed, copy.observedObject = false, particleMeshRef{}
		copy.suffixIssue, copy.objectReadIssue, copy.objectIssue, copy.targetIssue = nil, nil, nil, nil
		input.drag = &copy
	}
	return input
}

func (e *ParticleInstance) processNativeDrag(source *ParticleInstance, id int32, lookup func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	old, exists := source.modifierLinks.inputs[id]
	next, found := e.modifierLinks.inputs[id]
	if !exists || !found || old.drag == nil || next.drag == nil || old.drag.observed {
		return errors.New("native Drag Process lacks its physical fields")
	}
	if old.drag.object.IsNull() {
		return nil
	}
	if lookup == nil {
		return errors.New("native Drag Process lacks its current copy lookup")
	}
	copied, hit, err := lookup(old.drag.object)
	if err != nil {
		return err
	}
	if hit {
		next.drag.object = copied
	} else {
		next.drag.object = old.drag.object
	}
	return nil
}
