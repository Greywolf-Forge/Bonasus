// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"bonasusx5/internal/nap"
)

type currentKFResources interface {
	CurrentKFResource(uint16) (string, bool, error)
}

type currentKFResources32 interface {
	CurrentKFResource32(uint32) (string, bool, error)
}

type CurrentAnimationWrapper struct {
	actor               *nap.CurrentActor
	assets              *nap.CurrentAssets
	resources           currentKFResources
	pendingKF           *nap.CurrentKFSource
	cacheRetirement     *currentAnimationCacheRetirement
	pageMax             int32
	registerWrapperText bool
	recent              []uint16
	registrations       []unitTextRegistration
	failed              error
	observeKFCall       func(CurrentKFCallObservation)
}

type unitTextRegistration struct {
	sequence uint16
	handle   uint64
}

func NewCurrentAnimationWrapper(actor *nap.CurrentActor, assets *nap.CurrentAssets, pageMax int32) (*CurrentAnimationWrapper, error) {
	if actor == nil || assets == nil {
		return nil, errors.New("CURRENT animation wrapper requires its actual Actor and asset owner")
	}
	v := newCurrentAnimationWrapper(actor, assets, pageMax, actor.BorrowKFM())
	return &v, nil
}

func newCurrentAnimationWrapper(actor *nap.CurrentActor, assets *nap.CurrentAssets, pageMax int32, resources currentKFResources) CurrentAnimationWrapper {
	return CurrentAnimationWrapper{actor: actor, assets: assets, resources: resources, pageMax: pageMax}
}

func (v *CurrentAnimationWrapper) Actor() *nap.CurrentActor {
	if v == nil {
		return nil
	}
	return v.actor
}

func (v *CurrentAnimationWrapper) RegisterText() bool {
	if v == nil {
		return false
	}
	return v.registerWrapperText
}

func (v *CurrentAnimationWrapper) SetRegisterText(enabled bool) {
	v.registerWrapperText = enabled
}

func (v *CurrentAnimationWrapper) SetPageMax(value int32) {
	v.pageMax = value
}

func (v *CurrentAnimationWrapper) failure(err error) error {
	if err != nil && v.failed == nil {
		v.failed = err
	}
	return err
}

func (v *CurrentAnimationWrapper) requireSequenceCaller() error {
	if v == nil || v.actor == nil || v.resources == nil || v.assets == nil {
		return errors.New("CURRENT KF presence has no actual wrapper/cache receiver")
	}

	if v.failed != nil {
		return fmt.Errorf("CURRENT KF presence retains a failed source prefix: %w", v.failed)
	}
	if v.pendingKF != nil {
		return v.failure(errors.New("CURRENT KF presence retains an unfinished acquisition"))
	}
	return nil
}

func (v *CurrentAnimationWrapper) presenceWithEvents(id uint16, registerEvents bool) (bool, error) {
	if err := v.requireSequenceCaller(); err != nil {
		return false, err
	}
	if slices.Contains(v.actor.LoadedSequences(), id) {
		return true, nil
	}
	return v.loadSequenceWithEvents(id, registerEvents)
}

func (v *CurrentAnimationWrapper) physicalPresenceWithEvents(id uint16, registerEvents bool) (bool, error) {
	return v.physicalPresenceKeyWithEvents(uint32(id), registerEvents)
}

func (v *CurrentAnimationWrapper) physicalPresenceKeyWithEvents(key uint32, registerEvents bool) (bool, error) {
	id := uint16(key)
	if err := v.requireSequenceCaller(); err != nil {
		return false, err
	}
	sequence, found, err := v.actor.LoadedSequence(id)
	if err != nil {
		return false, v.failure(err)
	}
	if found && !sequence.IsNull() {
		return true, nil
	}
	return v.loadSequenceKeyWithEvents(key, registerEvents)
}

func (v *CurrentAnimationWrapper) PreloadAll(registerEvents bool) error {
	if err := v.requireSequenceCaller(); err != nil {
		return err
	}
	ids, err := v.actor.BorrowKFM().ActionIDs32()
	if err != nil {
		return v.failure(err)
	}
	for _, id := range ids {
		if _, err := v.physicalPresenceKeyWithEvents(id, registerEvents); err != nil {
			return err
		}
	}
	return nil
}

func (v *CurrentAnimationWrapper) ActivateAdditionalSequence(id uint16, options nap.CurrentActivation, registerEvents bool) (bool, error) {
	return v.ActivateAdditionalSequenceKey(uint32(id), options, registerEvents)
}

func (v *CurrentAnimationWrapper) ActivateAdditionalSequenceKey(key uint32, options nap.CurrentActivation, registerEvents bool) (bool, error) {
	if _, err := v.physicalPresenceKeyWithEvents(key, registerEvents); err != nil {
		return false, err
	}
	accepted, err := v.actor.ActivateAdditionalSequence(uint16(key), options)
	if err != nil {
		return accepted, v.failure(err)
	}
	return accepted, nil
}

func (v *CurrentAnimationWrapper) loadSequenceWithEvents(id uint16, registerEvents bool) (bool, error) {
	return v.loadSequenceKeyWithEvents(uint32(id), registerEvents)
}

func (v *CurrentAnimationWrapper) loadSequenceKeyWithEvents(key uint32, registerEvents bool) (present bool, err error) {
	id := uint16(key)
	observation := CurrentKFCallObservation{SequenceID: id, RegisterEvents: registerEvents, Stage: "request"}
	if observe := v.observeKFCall; observe != nil {
		defer func() {
			if err != nil {
				observation.Error = err.Error()
			}
			observe(observation)
		}()
	}

	requested, nonnull, err := v.queryKFResource(key)
	observation.Requested = requested
	if err != nil {
		return false, v.failure(err)
	}
	if !nonnull {
		return false, nil
	}

	observation.Stage, observation.AcquireFlags = "acquire", 0x24
	source, err := v.assets.AcquireKF(requested, 0x24)
	observation.SourcePresent = source != nil
	if source != nil {
		observation.Reference = source.Reference
		v.pendingKF = source
	}
	if err != nil {

		var pending interface{ FinishCleanup() error }
		if source == nil && errors.Is(err, fs.ErrNotExist) && !errors.As(err, &pending) {
			return false, nil
		}
		return false, v.failure(err)
	}
	if source == nil {
		return false, nil
	}
	observation.Stage, observation.AdoptionCalled = "adopt", true
	observation.Adopted, err = v.actor.LoadCurrentSequence(id, source)
	if err != nil {
		return false, v.failure(err)
	}

	if registerEvents {
		observation.Stage = "register"
		if err := v.registerSequenceText(id); err != nil {
			return false, v.failure(err)
		}
	}
	observation.Stage = "release"
	if err := source.ReleaseRoot(); err != nil {
		return false, v.failure(err)
	}
	v.pendingKF = nil
	observation.Stage, observation.Completed = "complete", true

	return true, nil
}

func (v *CurrentAnimationWrapper) queryKFResource(key uint32) (string, bool, error) {
	if resources, ok := v.resources.(currentKFResources32); ok {
		return resources.CurrentKFResource32(key)
	}
	if key > 0xffff {
		return "", false, errors.New("CURRENT full DWORD KF query requires its physical Tool resource adapter")
	}
	return v.resources.CurrentKFResource(uint16(key))
}

func (v *CurrentAnimationWrapper) registerSequenceText(id uint16) error {
	sequence, found, err := v.actor.LoadedSequence(id)
	if err != nil || !found || sequence.IsNull() {
		return err
	}
	keys, err := sequence.TextKeys()
	if err != nil {
		return err
	}

	for _, key := range keys {
		handle, err := v.actor.RegisterEvent(nap.CurrentEventRegistration{Kind: nap.CurrentTextEvent, Sequence: id, Text: key.Value})
		if err != nil {
			return err
		}
		v.registrations = append(v.registrations, unitTextRegistration{sequence: id, handle: handle})
	}
	return nil
}

func (v *CurrentAnimationWrapper) unload(id uint16, wrapper bool) error {
	if _, err := v.actor.UnloadSequence(id); err != nil {
		return err
	}

	if wrapper {
		for _, registration := range v.registrations {
			if registration.sequence == id {
				v.actor.UnregisterEvent(registration.handle)
			}
		}

		v.registrations = nil
	}
	return nil
}

func (v *CurrentAnimationWrapper) SelectSequence(id uint16, registerEvents bool) (bool, error) {
	return v.SelectSequenceKey(uint32(id), registerEvents)
}

func (v *CurrentAnimationWrapper) SelectSequenceKey(key uint32, registerEvents bool) (bool, error) {
	id := uint16(key)
	if err := v.requireSequenceCaller(); err != nil {
		return false, err
	}
	sequence, found, err := v.actor.LoadedSequence(id)
	if err != nil {
		return false, v.failure(err)
	}
	if !found || sequence.IsNull() {
		if _, err := v.loadSequenceKeyWithEvents(key, registerEvents); err != nil {
			return false, err
		}
	}
	if v.actor.State().Desired != id {
		if id != nap.CurrentNoSequence {
			_, found, err := v.actor.LoadedSequence(id)
			if err != nil {
				return false, v.failure(err)
			}
			if !found {
				return false, nil
			}
		}
		if err := v.actor.RequestSequence(id); err != nil {
			return false, v.failure(err)
		}
		v.actor.MarkCallbacksDirty()
	}
	if err := v.rememberSequence(id); err != nil {
		return false, v.failure(err)
	}
	return true, nil
}

func (v *CurrentAnimationWrapper) rememberSequence(id uint16) error {

	v.recent = slices.DeleteFunc(v.recent, func(other uint16) bool { return other == id })
	if v.pageMax > 0 && len(v.recent) >= int(v.pageMax) {
		tail := v.recent[len(v.recent)-1]
		v.recent = v.recent[:len(v.recent)-1]
		if err := v.unload(tail, true); err != nil {
			return err
		}
	}
	v.recent = append(v.recent, 0)
	copy(v.recent[1:], v.recent[:len(v.recent)-1])
	v.recent[0] = id
	return nil
}

func (v *CurrentAnimationWrapper) Destroy() error {
	if v == nil {
		return nil
	}
	if f := v.cacheRetirement; f != nil && (f.failure != nil || f.pending != nil || f.index < len(f.keys)) {
		return errors.New("CURRENT wrapper terminal retains an unfinished cache walk")
	}
	if v.pendingKF != nil {
		return errors.New("CURRENT wrapper terminal retains an unfinished KF acquisition")
	}
	var cleanup interface{ FinishCleanup() error }
	if errors.As(v.failed, &cleanup) {
		return fmt.Errorf("CURRENT wrapper terminal retains unfinished SOURCE cleanup: %w", v.failed)
	}
	if v.actor == nil {
		if len(v.registrations) != 0 {
			return errors.New("CURRENT wrapper registrations lost their actual Actor")
		}
		return nil
	}
	for _, registration := range v.registrations {
		v.actor.UnregisterEvent(registration.handle)
	}
	v.registrations = nil

	if err := v.actor.Destroy(); err != nil {
		return v.failure(err)
	}
	v.actor = nil

	v.assets, v.resources = nil, nil
	v.recent = nil
	return nil
}
