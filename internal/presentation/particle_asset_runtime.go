// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
)

func CurrentParticleRuntimeResolver(process *ParticleProcess) nap.CurrentAssetRuntimeResolver {
	return func(view nap.CurrentSourceView, reference nap.AssetRef) (nap.CurrentAssetRuntime, error) {
		if view.Walk == nil {
			return nap.CurrentAssetRuntime{}, errors.New("particle resolver lacks the SOURCE record table")
		}
		hasSystem := false
		for _, record := range view.Walk.Records {
			if record.Type == "NiParticleSystem" || record.Type == "NiMeshParticleSystem" {
				hasSystem = true
				break
			}
		}
		if !hasSystem {
			return nap.CurrentAssetRuntime{}, nil
		}
		source := &EffectSource{Source: reference.Source, SHA256: reference.SHA256}
		if err := source.prepareDecoded(view.Data, view.Header, view.Walk, view.DetachedAVRoots()...); err != nil {
			return nap.CurrentAssetRuntime{}, err
		}
		return nap.CurrentAssetRuntime{
			Source: func(world nap.CurrentWorld) (nap.CurrentRuntime, error) {
				runtime, err := newParticleInstanceControls(source, EffectModel{Path: view.Path, Scale: 1}, ParticleWorld(world), process, true, func(*nap.InlineRig) (*nap.InlinePlayback, error) { return nil, nil })
				if err != nil {
					return nil, err
				}
				if err := runtime.bindSourceParticleData(view); err != nil {
					return nil, err
				}
				if err := runtime.bindSourceParticleModifiers(view); err != nil {
					return nil, err
				}
				if err := runtime.bindSourceParticleColliders(view); err != nil {
					return nil, err
				}
				for j := range runtime.emitters {
					if err := view.BindEmissionPlayback(runtime.emitters[j].playback); err != nil {
						return nil, err
					}
				}
				return runtime, nil
			},
			NativeClone: NativeParticleRuntimeClone(process),
			Bind:        BindCurrentParticleImport,
		}, nil
	}
}

func (e *ParticleInstance) BindSourceControls(controls *nap.InlinePlayback) error {
	if e == nil || controls == nil {
		return errors.New("particle SOURCE lacks its common controls owner")
	}
	if e.controls != nil && e.controls != controls {
		return errors.New("particle SOURCE controls were already constructed")
	}
	e.controls = controls
	for i := range e.emitters {
		if err := e.emitters[i].playback.BindCurrentInputs(controls); err != nil {
			return err
		}
	}
	return nil
}
