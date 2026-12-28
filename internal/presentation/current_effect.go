// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type CurrentEffect struct {
	Source *EffectSource
	Rig    *nap.Rig
}

func PrepareCurrentEffect(source *EffectSource) (*CurrentEffect, error) {
	if source == nil || source.Walk == nil {
		return nil, errors.New("CURRENT effect source is not loaded")
	}
	if source.Issue != "" {
		return nil, errors.New(source.Issue)
	}
	header, err := nap.DecodeNIFContainerHeader(source.Data)
	if err != nil {
		return nil, err
	}
	rig, err := nap.PrepareCurrentRig(source.Data, header, *source.Walk)
	if err != nil {
		return nil, err
	}
	return &CurrentEffect{Source: source, Rig: rig}, nil
}

func (e *CurrentEffect) Import(tree *nap.CurrentTree, model EffectModel, process *ParticleProcess) (*nap.CurrentImport, error) {
	origin, err := tree.Import(e.Rig, func(world nap.CurrentWorld) (nap.CurrentRuntime, error) {
		return NewParticleInstance(e.Source, model, ParticleWorld(world), process)
	})
	if err != nil {
		return nil, err
	}
	if err = BindCurrentParticleImport(origin); err != nil {
		return origin, err
	}
	return origin, nil
}

func BindCurrentParticleImport(origin *nap.CurrentImport) error {
	return bindCurrentParticleImport(origin, true)
}

func bindCurrentParticleImport(origin *nap.CurrentImport, link bool) error {
	if origin == nil || origin.Tree() == nil {
		return errors.New("CURRENT particle binding has no import")
	}
	runtime, ok := origin.Runtime().(*ParticleInstance)
	if !ok {
		return nil
	}
	if runtime.currentImport != nil && runtime.currentImport != origin {
		return errors.New("CURRENT particle runtime already belongs to another import")
	}
	runtime.currentImport = origin
	runtime.BindCurrentVisibility(func(occurrence int) bool {
		id, err := origin.Object(occurrence)
		return err == nil && origin.Tree().Visible(id)
	})
	if err := runtime.finishNativeParticleClone(); err != nil {
		return err
	}
	if link {
		if err := runtime.bindCurrentParticleLinks(); err != nil {
			return err
		}
		return runtime.controls.PostLinkCurrentParticleControllers(origin)
	}
	for i := range runtime.emitters {
		slot := &runtime.emitters[i]
		if err := origin.BindSnapshotEmissionPlayback(slot.occurrence, slot.playback); err != nil {
			return err
		}
	}
	return nil
}

func cloneCurrentParticleRuntime(process *ParticleProcess) nap.CurrentRuntimeSnapshotFactory {
	var meshes *particleMeshSnapshot
	return func(runtime nap.CurrentRuntime, world nap.CurrentWorld, snapshotPartition nap.CurrentSkinPartitionSnapshot, snapshotAV nap.CurrentAVSnapshot) (nap.CurrentRuntime, error) {
		particle, ok := runtime.(*ParticleInstance)
		if !ok {
			return nil, fmt.Errorf("CURRENT runtime %T has no presentation clone", runtime)
		}

		if meshes == nil || meshes.av != snapshotAV {
			meshes = newParticleMeshSnapshot(snapshotAV)
		}
		return particle.cloneCurrent(ParticleWorld(world), process, snapshotPartition, meshes)
	}
}

func bindClonedCurrentTree(tree *nap.CurrentTree) error {
	for _, origin := range tree.Imports() {

		if err := bindCurrentParticleImport(origin, false); err != nil {
			return err
		}
	}
	return nil
}

func CloneCurrentTree(source *nap.CurrentTree, clock *nap.InlineTimeCache, process *ParticleProcess) (*nap.CurrentTree, error) {
	return bindCurrentSnapshot(source.Clone(clock, cloneCurrentParticleRuntime(process)))
}

func CloneCurrentDraw(source *nap.CurrentTree, root int, process *ParticleProcess) (*nap.CurrentTree, error) {
	return bindCurrentSnapshot(source.CloneDraw(root, new(nap.InlineTimeCache), cloneCurrentParticleRuntime(process)))
}

func bindCurrentSnapshot(tree *nap.CurrentTree, err error) (*nap.CurrentTree, error) {
	if err != nil {
		return nil, err
	}
	if err := bindClonedCurrentTree(tree); err != nil {
		return nil, err
	}
	return tree, nil
}

func ClonePlotCurrentTree(source *nap.PlotMetadata, clock *nap.InlineTimeCache, process *ParticleProcess) (*nap.CurrentTree, *nap.CurrentPlotExecution, error) {
	tree, execution, err := source.CloneCurrentExecution(clock, cloneCurrentParticleRuntime(process))
	if err != nil {
		return nil, nil, err
	}
	if err := bindClonedCurrentTree(tree); err != nil {
		execution.Close()
		return nil, nil, err
	}
	return tree, execution, nil
}

func CurrentParticles(tree *nap.CurrentTree) ([]*CityParticleView, error) {
	var result []*CityParticleView
	for _, node := range tree.ParticleOccurrences() {
		runtime, ok := node.Import.Runtime().(*ParticleInstance)
		if !ok {
			return nil, errors.New("CURRENT particle has no presentation owner")
		}
		index, ok := runtime.byOccurrence[node.Occurrence]
		if !ok {
			return nil, errors.New("CURRENT particle occurrence is absent from its runtime")
		}
		result = append(result, &runtime.particles[index])
	}
	return result, nil
}

func BindCurrentParticleProcess(tree *nap.CurrentTree, process *ParticleProcess) {
	for _, origin := range tree.Imports() {
		if runtime, ok := origin.Runtime().(*ParticleInstance); ok {
			runtime.BindParticleProcess(process)
		}
	}
}
