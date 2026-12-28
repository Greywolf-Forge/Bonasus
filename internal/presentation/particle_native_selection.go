// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type particleNativeSelection struct {
	sourceIdentity     nap.CurrentImportIdentity
	selectedOccurrence int
	sealed             bool
}

var _ nap.CurrentNativeSelectionBinding = (*ParticleInstance)(nil)

func NativeCloneSelectedParticleMesh(template nap.CurrentAVReference, process *ParticleProcess) (*nap.CurrentImport, nap.CurrentAVReference, error) {
	out, err := template.NativeCloneSelected(func(source nap.CurrentRuntime, world nap.CurrentWorld) (nap.CurrentRuntime, error) {
		particle, ok := source.(*ParticleInstance)
		if !ok || particle == nil {
			return nil, fmt.Errorf("selected native mesh reached runtime %T", source)
		}
		return particle.beginNativeParticleCloneScope(ParticleWorld(world), process, true)
	})
	if err != nil {
		return out, nap.CurrentAVReference{}, err
	}
	if err := BindCurrentParticleImport(out); err != nil {
		return out, nap.CurrentAVReference{}, err
	}
	root, err := out.RootReference()
	return out, root, err
}

func (e *ParticleInstance) BindNativeSelection(source *nap.CurrentImport, selectedOccurrence int) error {
	if e == nil || e.nativeSelection == nil || !e.nativeSelection.sourceIdentity.IsNull() ||
		!e.nativeStaged || e.nativeSource == nil || e.currentImport != nil ||
		source == nil || source != e.nativeSource.currentImport || source.Identity().IsNull() {
		return errors.New("selected native mesh requires one actual source binding")
	}
	object, err := source.Object(selectedOccurrence)
	if err != nil || object < 0 {
		return errors.New("selected native mesh occurrence is absent from its current source")
	}
	occurrence, err := source.ObjectOccurrence(object)
	if err != nil || occurrence != selectedOccurrence {
		return errors.New("selected native mesh has inconsistent current provenance")
	}
	e.nativeSelection.sourceIdentity = source.Identity()
	e.nativeSelection.selectedOccurrence = selectedOccurrence
	return nil
}

func (e *ParticleInstance) selectedNativeObjectStage(occurrence int) error {
	if !e.nativeStaged || e.nativeSource == nil || e.currentImport == nil ||
		e.nativeSelection == nil || e.nativeSelection.sourceIdentity.IsNull() || e.nativeSelection.sealed {
		return errors.New("selected native mesh has no active object stage")
	}
	old, err := e.nativeSource.currentImport.Object(occurrence)
	if err != nil || old < 0 {
		return errors.New("selected native mesh stage lacks its actual source AV")
	}
	next, err := e.currentImport.Object(occurrence)
	if err != nil || next < 0 {
		return errors.New("selected native mesh stage precedes common AV registration")
	}
	return nil
}

func (e *ParticleInstance) constructSelectedNativeObject(occurrence int) error {
	if err := e.selectedNativeObjectStage(occurrence); err != nil {
		return err
	}
	if _, system := e.nativeSource.byOccurrence[occurrence]; system {
		return errors.New("selected native mesh reaches a System at its constructor")
	}
	if e.nativeConstructed[occurrence] {
		return errors.New("selected native mesh repeats a constructor")
	}
	e.nativeConstructed[occurrence] = true
	return nil
}

func (e *ParticleInstance) copySelectedNativeObjectNET(occurrence int) error {
	if err := e.selectedNativeObjectStage(occurrence); err != nil {
		return err
	}
	if !e.nativeConstructed[occurrence] || e.nativeCopied[occurrence] {
		return errors.New("selected native mesh ObjectNET has invalid stage")
	}

	return nil
}

func (e *ParticleInstance) copySelectedNativeObjectMembers(occurrence int) error {
	if err := e.selectedNativeObjectStage(occurrence); err != nil {
		return err
	}
	if !e.nativeConstructed[occurrence] || e.nativeCopied[occurrence] {
		return errors.New("selected native mesh CopyMembers has invalid stage")
	}
	e.nativeCopied[occurrence] = true
	return nil
}

func (e *ParticleInstance) processSelectedNativeObjectMembers(occurrence int) error {
	if err := e.selectedNativeObjectStage(occurrence); err != nil {
		return err
	}
	if !e.nativeCopied[occurrence] || e.nativeProcessed[occurrence] {
		return errors.New("selected native mesh Process has invalid stage")
	}
	e.nativeProcessed[occurrence] = true
	return nil
}

func (e *ParticleInstance) requireNoSelectedSystemStorage() error {
	if len(e.byOccurrence) != 0 || len(e.systems) != 0 || len(e.systemStates) != 0 ||
		len(e.particles) != 0 || len(e.emitters) != 0 || len(e.worldInitialized) != 0 || len(e.lightScopes) != 0 ||
		len(e.meshSystems) != 0 || len(e.meshUpdates) != 0 || len(e.meshes) != 0 ||
		len(e.colliders) != 0 || len(e.colliderManagers) != 0 || len(e.modifierLinks.physical) != 0 ||
		len(e.modifierLinks.payloads) != 0 || len(e.modifierLinks.inputs) != 0 || len(e.modifierLinks.targets) != 0 ||
		len(e.modifierLinks.names) != 0 || e.emission != nil || e.unemitted != 0 {
		return errors.New("selected ordinary mesh contains unreconciled particle storage")
	}
	return nil
}

func (e *ParticleInstance) finishSelectedNativeObjects() error {
	if !e.nativeConstructed[e.nativeSelection.selectedOccurrence] {
		return errors.New("selected native mesh omitted its selected constructor")
	}
	for occurrence := range e.nativeConstructed {
		if !e.nativeCopied[occurrence] || !e.nativeProcessed[occurrence] {
			return errors.New("selected native mesh finish omitted a reached object stage")
		}
	}
	if err := e.requireNoSelectedSystemStorage(); err != nil {
		return err
	}
	e.nativeSelection.sealed = true
	return nil
}

func (e *ParticleInstance) validateSelectedParticleMeshStorage() error {
	if e == nil || e.nativeSelection == nil || e.nativeSelection.sourceIdentity.IsNull() ||
		!e.nativeSelection.sealed || e.nativeStaged || e.nativeSource != nil {
		return errors.New("selected native mesh projection has not completed Process")
	}
	return e.requireNoSelectedSystemStorage()
}

func (e *ParticleInstance) cloneSelectedParticleMeshStorage(worlds ParticleWorld, process *ParticleProcess) (*ParticleInstance, error) {
	if err := e.validateSelectedParticleMeshStorage(); err != nil {
		return nil, err
	}
	if e.source == nil || worlds == nil || e.controls == nil {
		return nil, errors.New("selected native mesh snapshot lacks its source/world/controls")
	}
	return &ParticleInstance{source: e.source, model: e.model, worlds: worlds, process: process,
		nativeSelection: e.nativeSelection, byOccurrence: make(map[int]int), controls: e.controls.CloneState()}, nil
}
