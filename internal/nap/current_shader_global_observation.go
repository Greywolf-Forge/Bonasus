// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentShaderGlobalObservation struct {
	factory    *currentShaderFactory
	role       *CurrentTree
	entries    map[string]currentShaderGlobalObservedEntry
	sealed     bool
	capture    *currentShaderRoleCapture
	projection *CurrentShaderParameterObservation
}

type currentShaderGlobalObservedEntry struct {
	identity *currentShaderGlobal
	value    currentShaderGlobal
}

func (a *CurrentAssets) CaptureCurrentShaderGlobals(role *CurrentTree) (*CurrentShaderGlobalObservation, error) {
	if role == nil {
		return nil, unsupportedCurrent("GLOBAL role observation requires its actual CURRENT snapshot")
	}
	observation := &CurrentShaderGlobalObservation{role: role}
	if proof := role.plotCloneRequest; proof != nil && proof.capture != nil {
		scope := proof.capture
		if !scope.active || scope.globals != nil {
			return nil, unsupportedCurrent("GLOBAL role projection has no active capture or already captured its bank")
		}
		observation.role, observation.capture = nil, scope
		scope.globals = observation
	}
	if a == nil || a.shaderFactory == nil {
		observation.sealed = true
		return observation, nil
	}
	factory := a.shaderFactory
	backend, ok := factory.backend.(CurrentShaderGlobalBackend)
	if !ok {
		return nil, unsupportedCurrent("GLOBAL role observation requires the current renderer transport receiver")
	}
	observation.factory = factory
	accepted, err := backend.ShaderGlobal(CurrentShaderGlobalRequest{
		factory: factory, op: currentShaderGlobalObserve, observation: observation,
	})
	if err != nil {
		return nil, err
	}
	if !accepted || !observation.sealed {
		return nil, unsupportedCurrent("GLOBAL role observation did not receive its actual completed owner reply")
	}
	return observation, nil
}

func (r CurrentShaderGlobalRequest) captureObservation() (bool, error) {
	out := r.observation
	if r.factory == nil || out == nil || out.factory != r.factory || out.sealed ||
		out.role == nil && (out.capture == nil || !out.capture.active || out.capture.globals != out) {
		return false, unsupportedCurrent("GLOBAL observation request is missing, foreign or already completed")
	}
	if entries := r.factory.observedGlobals; entries != nil {
		out.entries, out.sealed = entries, true
		return true, nil
	}
	entries := make(map[string]currentShaderGlobalObservedEntry, len(r.factory.globals))
	for name, entry := range r.factory.globals {
		if entry == nil {

			continue
		}
		value := *entry
		value.data = slices.Clone(entry.data)
		entries[name] = currentShaderGlobalObservedEntry{identity: entry, value: value}
	}
	r.factory.observedGlobals = entries
	out.entries, out.sealed = entries, true
	return true, nil
}

func (o *CurrentShaderGlobalObservation) observedEntry(t *CurrentShaderTechnique, pose *Pose, name string) (*currentShaderGlobal, error) {
	if o == nil || !o.sealed || o.role == nil || pose == nil || pose.current == nil || pose.current.tree != o.role {
		return nil, unsupportedCurrent("GLOBAL observation is absent or belongs to another CURRENT role")
	}
	return o.observedValue(t, name)
}

func (o *CurrentShaderGlobalObservation) observedValue(t *CurrentShaderTechnique, name string) (*currentShaderGlobal, error) {
	if t == nil || t.factory == nil || o.factory == nil || t.factory != o.factory {
		return nil, unsupportedCurrent("GLOBAL observation has no matching live factory")
	}
	entry, present := o.entries[name]
	if !present {
		return nil, unsupportedCurrent("GLOBAL role observed no entry for %q", name)
	}

	if entry.identity == nil || entry.identity.refs == 0 || o.factory.globals[name] != entry.identity {
		return nil, unsupportedCurrent("GLOBAL role entry %q has retired or changed its physical registration", name)
	}
	return &entry.value, nil
}

func (t *CurrentShaderTechnique) ApplyObservedGlobalVector(index int, observation *CurrentShaderGlobalObservation, pose *Pose) error {
	name, err := t.globalVectorParameter(index)
	if err != nil {
		return err
	}
	entry, err := observation.observedEntry(t, pose, name)
	if err != nil {
		return err
	}
	vector, err := entry.vector()
	if err != nil {
		return err
	}
	return t.SetVector(index, vector)
}
