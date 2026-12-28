// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
)

type particleDataPayload struct{ data *ParticleData }

func (p *particleDataPayload) ParticleEffectsNode() (nap.CurrentAVReference, error) {
	if p == nil || p.data == nil || p.data.retired || p.data.mesh == nil || !p.data.mesh.linked {
		return nap.CurrentAVReference{}, errors.New("Mesh Effects requires its live linked Data+68")
	}
	ref := p.data.mesh.node.Borrow()
	if ref.IsNull() {
		return ref, errors.New("Mesh Effects has NULL Data+68")
	}
	return ref, nil
}

func (p *particleDataPayload) ReleaseParticleDataMembers() error {
	if p == nil || p.data == nil {
		return errors.New("ParticleData lost its physical payload")
	}
	return p.data.ReleaseParticleDataMembers()
}
func (p *ParticleData) bindPhysicalPayload() error {
	if p.physicalPayload != nil {
		return errors.New("ParticleData physical payload already bound")
	}
	p.physicalPayload = &particleDataPayload{data: p}
	if err := p.current.BindMembers(p.physicalPayload); err != nil {
		return err
	}
	var err error
	p.drawBorrow, err = p.current.DrawBorrow()
	return err
}

func (p *ParticleData) DrawBorrow() nap.CurrentParticleDataDrawBorrow {
	if p == nil {
		return nap.CurrentParticleDataDrawBorrow{}
	}
	return p.drawBorrow
}

func (p *ParticleData) relocatePhysicalPayload() {
	if p.physicalPayload != nil {
		p.physicalPayload.data = p
	}
}

func (e *ParticleInstance) bindSourceParticleData(view nap.CurrentSourceView) error {
	owners := make(map[uint32]int)
	for index, system := range e.source.Systems {
		if _, found := owners[system.DataRecord]; found {
			return errors.New("shared SOURCE ParticleData needs its single mutable typed payload")
		}
		owners[system.DataRecord] = index
	}
	for _, record := range view.Walk.Records {
		if record.Type != "NiPSysData" && record.Type != "NiMeshPSysData" {
			continue
		}
		ref, err := view.ParticleDataReference(int(record.Index))
		if err != nil {
			return err
		}
		var data *ParticleData
		if index, reached := owners[record.Index]; reached {
			data = &e.systems[index]
		} else {
			value, err := newParticleData(record.ParticleData, e.process)
			if err != nil {
				return err
			}
			data = &value
		}
		data.current = ref
		if err := data.bindPhysicalPayload(); err != nil {
			return err
		}
	}
	e.sourceDataView = &view
	return nil
}

func (e *ParticleInstance) LinkSourceGeometry(origin *nap.CurrentImport, record int) error {
	if origin == nil || origin.Tree() == nil || origin.Runtime() != e ||
		(e.currentImport != nil && e.currentImport != origin) {
		return errors.New("particle Geometry Link has no actual runtime import")
	}
	e.currentImport = origin
	return e.linkSourceSystemData(int32(record))
}

func (e *ParticleInstance) linkSourceSystemData(record int32) error {
	if e.sourceDataView == nil {
		return nil
	}
	for index, system := range e.source.Systems {
		if int32(system.System) != record {
			continue
		}
		occurrence, err := e.currentImport.RecordOccurrence(int(record))
		if err != nil {
			return err
		}
		if occurrence != system.Occurrence {
			return errors.New("particle Geometry Link disagrees with the physical AV occurrence")
		}
		if err := e.bindPhysicalSystem(occurrence, index); err != nil {
			return err
		}
		ref, err := e.sourceDataView.ParticleDataReference(int(system.DataRecord))
		if err != nil {
			return err
		}
		if err := e.systemStates[index].data.Set(ref, true); err != nil {
			return err
		}
	}
	return nil
}
func (e *ParticleInstance) CopyNativeGeometryBase(occurrence int) error {
	index, system := e.byOccurrence[occurrence]
	if !system {
		return nil
	}
	source := e.nativeSource
	ref := source.systemStates[index].data.Borrow()
	if ref.IsNull() {
		return errors.New("particle system has no source data owner")
	}
	return e.systemStates[index].data.Set(ref, false)
}

func releaseParticleReferenceArray[T interface {
	comparable
	IsNull() bool
	Release() error
	FinishRelease() error
}](array *meshPointerArray[T], started *bool, next *int, pending *bool) error {
	if !*started {
		*next = len(array.slots)
		*started = true
	}
	for *next > 0 {
		ref := array.slots[*next-1]
		if !ref.IsNull() {
			var err error
			if *pending {
				err = ref.FinishRelease()
			} else {
				err = ref.Release()
			}
			if err != nil {
				*pending = true
				return err
			}
		}
		*pending = false
		*next--
	}
	array.slots = nil
	return nil
}
func (p *ParticleData) ReleaseParticleDataMembers() error {
	if p == nil {
		return errors.New("ParticleData terminal lacks its payload")
	}
	if p.retired {
		return nil
	}
	if mesh := p.mesh; mesh != nil {
		if mesh.retirePhase == 0 {

			for mesh.retiringPool != nil || mesh.pools.size != 0 {
				if mesh.retiringPool == nil {
					mesh.pools.size--
					at := int(mesh.pools.size)
					if at >= len(mesh.pools.slots) {
						return errors.New("MeshData terminal pool high-water exceeds allocation")
					}
					mesh.retiringPool = mesh.pools.slots[at]
					mesh.pools.slots[at] = nil
					if mesh.retiringPool != nil {
						mesh.pools.count--
					}
				}
				if pool := mesh.retiringPool; pool != nil {
					if err := releaseParticleReferenceArray(&pool.nodes, &pool.retireStarted, &pool.retireNext, &pool.retirePending); err != nil {
						return err
					}
					mesh.retiringPool = nil
				}
			}
			mesh.pools.slots = nil
			mesh.retirePhase = 1
		}
		if mesh.retirePhase == 1 {
			if ref := mesh.node.Borrow(); !ref.IsNull() {
				var err error
				if mesh.nodeRetirePending {
					err = ref.FinishRelease()
				} else {
					err = ref.Release()
				}
				if err != nil {
					mesh.nodeRetirePending = true
					return err
				}
			}
			mesh.retirePhase = 2
		}
	}

	if p.retirePhase == 0 {
		p.Descriptions = nil
		p.RotationSpeeds = nil
		p.Radii, p.Sizes, p.Rotations, p.Angles, p.Axes = nil, nil, nil, nil, nil
		p.retirePhase = 1
	}
	if p.retirePhase == 1 {
		if err := p.current.RetireGeometryRenderer(); err != nil {
			return err
		}
		p.retirePhase = 2
	}
	p.Positions, p.Normals, p.Colors = nil, nil, nil
	p.retired = true
	return nil
}
func (p *ParticleData) physicalCount() (uint32, error) {
	if p == nil {
		return 0, fmt.Errorf("missing ParticleData")
	}
	return p.current.ReferenceCount()
}
