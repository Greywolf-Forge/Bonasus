//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type currentLightDeviceOwner struct {
	window      *Window
	device      *nap.CurrentLightDevice
	known       bool
	failure     error
	frame       *SourceFrameV2
	active      bool
	lastBind    nap.CurrentLightBindObservation
	bodyTail    bodyMaterialTail
	retirements map[nap.CurrentEffectProvenance]*currentLightEffectRetirement
}

type currentLightFramePrefix struct {
	owner      *currentLightDeviceOwner
	land       *Land
	target     sourceViewportTarget
	consumer   *drawConsumer
	progress   DrawProgress
	id, nonce  int64
	operations []nap.CurrentLightOperation
	completed  bool
	err        error
}

type currentLightEffectRetirement struct {
	identity   nap.EffectIdentity
	operations []nap.CurrentLightOperation
	completed  bool
	err        error
}

func newCurrentLightDeviceOwner(w *Window) *currentLightDeviceOwner {
	if w == nil {
		return nil
	}
	return &currentLightDeviceOwner{window: w, device: nap.NewCurrentLightDevice(), known: true}
}

func (w *Window) currentLightHistoryKnown() bool {
	o := w.currentLightOwnerOrNil()
	return o != nil && o.device != nil && o.known
}

func (w *Window) currentLightOwnerOrNil() *currentLightDeviceOwner {
	if w == nil || w.currentLightOwner == nil || w.currentLightOwner.window != w {
		return nil
	}
	return w.currentLightOwner
}

func (w *Window) untrackedLightWrite(operation string) {
	if o := w.currentLightOwnerOrNil(); o != nil {
		o.bodyTail = bodyMaterialTail{}
		if o.known || o.failure == nil {
			w.invalidateCurrentLightHistory(&nap.UnsupportedCurrent{Operation: operation})
		}
	}
}

func (w *Window) invalidateCurrentLightHistory(reason error) {
	o := w.currentLightOwnerOrNil()
	if o == nil {
		return
	}
	if reason == nil {
		reason = errors.New("CURRENT light device history contains an unobserved source write")
	}
	o.bodyTail = bodyMaterialTail{}
	o.known = false
	if o.failure == nil {
		o.failure = reason
	}
}

func (o *currentLightDeviceOwner) frameIdentity(frame *SourceFrameV2) error {
	if o == nil || o.window == nil || o.device == nil || o.window.currentLightOwner != o ||
		frame == nil || frame.land == nil || frame.land.window != o.window ||
		frame.renderer == nil || frame.renderer.window != o.window || frame.retired {
		return errors.New("CURRENT light frame has no same-Window constructed owner and Land")
	}
	w, r := o.window, frame.renderer
	if w.sourceRendererFrame != r || w.sourceRendererFrameBinding != r || r.early != frame ||
		r.earlyPending != nil || r.earlyFailure != nil || frame.consumer == nil ||
		frame.consumer != w.drawConsumer || frame.progress != w.drawFrame ||
		!w.normalCallbackV2 || !w.normalCallbackAttempted || !w.drawRunning ||
		frame.initial.id <= 0 || frame.initial.nonce <= 0 ||
		!frame.initial.acquired || !frame.initial.completed || !frame.initial.contextMatches ||
		frame.initial.released || frame.initial.releaseCalled ||
		frame.initial.window != r.identity.window || frame.initial.consumer != uint64(frame.target.viewport) ||
		frame.target.window != SourceWindowRID(r.identity.window) || !frame.target.child() ||
		!sameSourceEarlyOwner(frame.initial, frame.last) {
		return errors.Join(r.earlyFailure, errors.New("CURRENT light frame changed its actual acquired owner, consumer or progress"))
	}
	return nil
}

func (o *currentLightDeviceOwner) framePrefix(frame *SourceFrameV2) error {
	if err := o.frameIdentity(frame); err != nil {
		return err
	}
	p := frame.lightPrefix
	if o.frame != frame || p == nil || p.owner != o || !p.completed || p.err != nil ||
		p.land != frame.land || p.target != frame.target || p.consumer != frame.consumer ||
		p.progress != frame.progress || p.id != frame.initial.id || p.nonce != frame.initial.nonce {
		return errors.New("CURRENT light bind has no completed prefix on this exact acquired frame")
	}
	return nil
}

func (w *Window) beginCurrentLightFrame(frame *SourceFrameV2) error {
	if err := w.check(); err != nil {
		return err
	}
	return w.currentLightOwnerOrNil().beginFrame(frame)
}

func (o *currentLightDeviceOwner) beginFrame(frame *SourceFrameV2) error {
	if o == nil || o.window == nil || o.window.currentLightOwner != o || o.device == nil {
		return errors.New("CURRENT light BEGIN requires the Window's original device constructor")
	}
	o.bodyTail = bodyMaterialTail{}
	w := o.window
	if o.active {
		err := errors.New("CURRENT light BEGIN re-entered an active device operation")
		w.invalidateCurrentLightHistory(err)
		return err
	}
	if err := o.frameIdentity(frame); err != nil {
		return err
	}
	if o.frame != nil || frame.lightPrefix != nil {
		return errors.New("CURRENT light BEGIN cannot repeat or replace an acquired frame prefix")
	}
	if err := frame.land.checkSourceEarlyBegin(frame); err != nil {
		return err
	}
	p := &currentLightFramePrefix{owner: o, land: frame.land, target: frame.target,
		consumer: frame.consumer, progress: frame.progress, id: frame.initial.id, nonce: frame.initial.nonce}
	o.frame, frame.lightPrefix = frame, p
	o.active = true
	p.operations, p.err = o.device.BeginScene()
	o.active = false
	p.completed = p.err == nil
	if p.err != nil {
		w.invalidateCurrentLightHistory(p.err)
		return p.err
	}

	return nil
}

func (w *Window) bindCurrentLightFrame(frame *SourceFrameV2, program nap.CurrentLightProgram,
	read func() (nap.CurrentEffectStateIdentity, []nap.CurrentBoundLight, error)) (nap.CurrentLightBindObservation, error) {
	if err := w.check(); err != nil {
		return nap.CurrentLightBindObservation{}, err
	}
	return w.currentLightOwnerOrNil().bindFrame(frame, program, read)
}

func (o *currentLightDeviceOwner) bindFrame(frame *SourceFrameV2, program nap.CurrentLightProgram,
	read func() (nap.CurrentEffectStateIdentity, []nap.CurrentBoundLight, error)) (nap.CurrentLightBindObservation, error) {
	if o == nil || o.window == nil || o.window.currentLightOwner != o || o.device == nil {
		return nap.CurrentLightBindObservation{}, errors.New("CURRENT light bind requires the Window's original device constructor")
	}
	w := o.window
	if o.active {
		err := errors.New("CURRENT light bind re-entered an active device operation")
		w.invalidateCurrentLightHistory(err)
		return nap.CurrentLightBindObservation{}, err
	}
	if err := o.framePrefix(frame); err != nil {
		return nap.CurrentLightBindObservation{}, err
	}
	if err := frame.land.checkSourceEarlyBegin(frame); err != nil {
		return nap.CurrentLightBindObservation{}, err
	}
	if !o.known {
		w.invalidateCurrentLightHistory(errors.New("CURRENT light device history is unknown"))
		return nap.CurrentLightBindObservation{}, o.failure
	}
	o.active = true
	defer func() { o.active = false }()

	observation := o.device.BindObserved(program, read)
	o.lastBind = observation
	_, completed, err := observation.LightSelection()
	if err != nil {
		w.invalidateCurrentLightHistory(err)
		return observation, errors.Join(o.failure, err)
	}
	if !completed {
		err = errors.New("CURRENT light device returned an incomplete Bind observation")
		w.invalidateCurrentLightHistory(err)
		return observation, o.failure
	}
	if err := o.framePrefix(frame); err != nil {
		w.invalidateCurrentLightHistory(err)
		return observation, errors.Join(o.failure, err)
	}
	if !o.known {
		w.invalidateCurrentLightHistory(errors.New("CURRENT light device history is unknown"))
		return observation, o.failure
	}
	return observation, nil
}

func (w *Window) retireCurrentLightFrame(frame *SourceFrameV2) {
	o := w.currentLightOwnerOrNil()
	if o == nil || o.frame == nil {
		return
	}
	if frame == nil || o.frame != frame || frame.renderer == nil || frame.renderer.window != w ||
		!frame.retired || frame.renderer.early == frame || o.active {
		w.invalidateCurrentLightHistory(errors.New("CURRENT light frame retirement has no matching released terminal"))
		return
	}
	o.frame = nil
}

func (w *Window) releaseCurrentLightEffect(effect nap.CurrentEffectReference) error {
	if err := w.check(); err != nil {
		return err
	}
	o := w.currentLightOwnerOrNil()
	if o == nil || o.device == nil {
		return errors.New("CURRENT light retirement requires the Window's original device constructor")
	}
	return o.releaseEffect(effect)
}

func (o *currentLightDeviceOwner) releaseEffect(effect nap.CurrentEffectReference) error {
	if o == nil || o.window == nil || o.window.currentLightOwner != o || o.device == nil {
		return errors.New("CURRENT light retirement has no constructed Window owner")
	}
	if o.active {
		err := errors.New("CURRENT light retirement re-entered an active device operation")
		o.window.invalidateCurrentLightHistory(err)
		return err
	}
	kind, err := effect.Kind()
	if err != nil {
		return err
	}
	switch kind {
	case nap.DynamicDirectionalLight, nap.DynamicAmbientLight, nap.DynamicPointLight, nap.DynamicSpotLight:
	default:
		return &nap.UnsupportedCurrent{Operation: "CURRENT light device retirement requires the actual NiLight branch"}
	}
	identity, err := effect.Identity()
	if err != nil {
		return err
	}
	provenance := effect.Provenance()
	if provenance.IsNull() || provenance.Kind() != kind || provenance.Identity() != identity {
		return errors.New("CURRENT light retirement lost its physical constructor provenance")
	}
	if prior := o.retirements[provenance]; prior != nil {
		if prior.identity != identity {
			return errors.New("CURRENT light retirement changed its pending physical identity")
		}
		return prior.err
	}
	if o.retirements == nil {
		o.retirements = make(map[nap.CurrentEffectProvenance]*currentLightEffectRetirement)
	}
	pending := &currentLightEffectRetirement{identity: identity}
	o.retirements[provenance] = pending
	o.active = true
	pending.operations, pending.err = o.device.Release(identity)
	o.active = false
	pending.completed = pending.err == nil
	if pending.err != nil {
		o.window.invalidateCurrentLightHistory(pending.err)
	}
	return pending.err
}

func (w *Window) completeCurrentLightEffectRetirement(effect nap.CurrentEffectReference) {
	o := w.currentLightOwnerOrNil()
	if o == nil {
		return
	}
	provenance := effect.Provenance()
	if pending := o.retirements[provenance]; pending != nil && pending.completed {
		delete(o.retirements, provenance)
	}
}
