// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) CloneCurrent(worlds ParticleWorld, process *ParticleProcess, snapshotPartition nap.CurrentSkinPartitionSnapshot) (*ParticleInstance, error) {
	return e.cloneCurrent(worlds, process, snapshotPartition, nil)
}

func (e *ParticleInstance) cloneCurrent(worlds ParticleWorld, process *ParticleProcess, snapshotPartition nap.CurrentSkinPartitionSnapshot, meshes *particleMeshSnapshot) (*ParticleInstance, error) {
	if (meshes == nil || meshes.av.IsZero()) && e.hasMeshSnapshotStorage() {
		return nil, errors.New("MeshSystem immutable snapshot requires its observed AV references")
	}
	var out *ParticleInstance
	var err error
	if e.nativeSelection != nil {
		out, err = e.cloneSelectedParticleMeshStorage(worlds, process)
	} else {
		out, err = newParticleInstanceControls(e.source, e.model, worlds, process, false, func(*nap.InlineRig) (*nap.InlinePlayback, error) {
			return e.controls.CloneState(), nil
		})
	}
	if err != nil {
		return nil, err
	}
	out.snapshotValues = true
	out.modifierLinks = e.modifierLinks.snapshot()
	e.snapshotCurrentBounds(out)
	if err := e.snapshotDragObjects(out); err != nil {
		return nil, err
	}
	e.snapshotGravityObjects(out)
	e.snapshotVolumeObjects(out)
	out.systemStates = slices.Clone(e.systemStates)
	for i := range out.systemStates {
		out.systemStates[i].data = nap.CurrentParticleDataSlot{}
	}
	if err = e.cloneCurrentMeshes(out, snapshotPartition); err != nil {
		return nil, err
	}
	if err = e.cloneCurrentColliders(out); err != nil {
		return nil, err
	}
	if err = out.controls.RebaseCurrentParticleModifierOwner(e, out); err != nil {
		return nil, err
	}
	out.unemitted, out.issue = e.unemitted, e.issue
	out.worldInitialized = slices.Clone(e.worldInitialized)
	out.lightScopes = slices.Clone(e.lightScopes)
	for i := range e.systems {
		out.systems[i], err = e.cloneParticleDataValues(i)
		if err != nil {
			return nil, err
		}
		if e.systems[i].mesh != nil {
			out.systems[i].mesh, err = meshes.data(e.systems[i].mesh)
			if err != nil {
				return nil, err
			}
		}
	}
	if meshes != nil {
		if err := meshes.runtime(e, out); err != nil {
			return nil, err
		}
	}

	clear(out.emitters)
	out.emitters = out.emitters[:0]
	for _, source := range e.emitters {
		current := source
		current.parent = out
		current.data = &out.systems[out.byOccurrence[source.occurrence]]
		current.system = &out.systemStates[out.byOccurrence[source.occurrence]]
		if current.system.mapRetired && current.data.retired {
			continue
		}
		current.playback, err = source.playback.CloneStateWithSystemTime(&current.system.previous, out.controls)
		if err != nil {
			return nil, err
		}
		current.velocities = nil
		current.working = volumeBirth{}
		if source.bounds != nil {
			current.bounds = make(map[int]*particleBoundary, len(source.bounds))
			for id, b := range source.bounds {
				v := *b
				v.buckets = slices.Clone(b.buckets)
				current.bounds[id] = &v
			}
		}
		out.emitters = append(out.emitters, current)
	}
	if report := e.emission; report != nil {
		v := *report
		v.Issues = slices.Clone(report.Issues)
		if report.Last != nil {
			last := *report.Last
			v.Last = &last
		}
		v.Pending = make([]*nap.EmissionDemand, len(report.Pending))
		for i, d := range report.Pending {
			copy := *d
			copy.Offsets = slices.Clone(d.Offsets)
			if d.DeclinationVariation != nil {
				n := *d.DeclinationVariation
				copy.DeclinationVariation = &n
			}
			v.Pending[i] = &copy
		}
		out.emission = &v
	}
	return out, nil
}
