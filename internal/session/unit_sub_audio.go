//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type unitAudioLease = entityAudioLease

func (sub *unitSubRuntime) runSoundLease() unitAudioLease {
	return unitAudioLease{output: sub.runEndOutput, handle: sub.runEndHandle, retired: sub.runEndRetired}
}

func (sub *unitSubRuntime) retireAudio() error {
	if sub == nil {
		return nil
	}
	for len(sub.audioDebt) != 0 {
		if err := sub.audioDebt[0].stop(); err != nil {
			return err
		}
		sub.audioDebt[0] = unitAudioLease{}
		sub.audioDebt = sub.audioDebt[1:]
	}
	if err := sub.runSoundLease().stop(); err != nil {
		return err
	}
	sub.runEndHandle, sub.runEndOutput, sub.runEndRetired = 0, nil, nil
	return nil
}

type unitSoundSource struct {
	sub     *unitSubRuntime
	owner   *unitBodyRuntime
	root    int
	origin  *nap.CurrentImport
	art     uintptr
	prior   unitAudioLease
	point   [3]float32
	located bool
}

func (sub *unitSubRuntime) checkAudioOwner(q unitSubQueries) error {
	if err := q.check(); err != nil {
		return err
	}
	if sub == nil || sub.owner == nil || q.body.runtime != sub.owner || sub.owner.retired || sub.owner.retiring || q.art != sub.art.identity || sub.ordinal != q.ordinal || sub.ordinal < 0 {
		return errors.New("Unit sound is outside its actual Sub/ArtInfo lifetime")
	}
	if sub.ordinal < len(sub.owner.subs) {
		if sub.owner.subs[sub.ordinal] != sub {
			return errors.New("Unit sound replaced its registered physical Sub")
		}
	} else if !q.parent || sub.ordinal != len(sub.owner.subs) || sub.owner.pending != sub {
		return errors.New("Unit sound lost its pending constructor owner")
	}
	return nil
}

func (sub *unitSubRuntime) audioSource(call unitSubCall) (unitSoundSource, error) {
	if err := sub.checkAudioOwner(call.queries); err != nil {
		return unitSoundSource{}, err
	}
	return unitSoundSource{sub: sub, owner: sub.owner, root: sub.root, origin: sub.origin, art: sub.art.identity, prior: sub.runSoundLease()}, nil
}

func (s *unitSoundSource) validate(call unitSubCall) error {
	if err := s.sub.checkAudioOwner(call.queries); err != nil {
		return err
	}
	sub := s.sub
	if sub.owner != s.owner || call.queries.body.runtime != s.owner || sub.root != s.root || sub.origin != s.origin || sub.art.identity != s.art || call.queries.art != s.art || sub.runSoundLease() != s.prior {
		return errors.New("Unit sound continuation changed its actual root/ArtInfo/voice owner")
	}
	if s.located {
		world, err := s.owner.tree.World(s.root)
		if err != nil {
			return err
		}
		for axis, value := range world.Translation {
			if math.Float32bits(value) != math.Float32bits(s.point[axis]) {
				return errors.New("Unit sound continuation changed actual root World")
			}
		}
	}
	return nil
}

func (s *unitSoundSource) locate() error {
	if s.root < 0 {
		return errors.New("NULL Unit sound root has no World position")
	}
	world, err := s.owner.tree.World(s.root)
	if err != nil {
		return err
	}
	for _, value := range world.Translation {
		if !unitSubFinite(value) {
			return errors.New("Unit sound has nonfinite actual root World")
		}
	}
	s.point, s.located = world.Translation, true
	return nil
}

func unitFootstepName(q unitSubQueries, tag int32) (string, error) {
	count, err := q.footstepCount()
	if err != nil {
		return "", err
	}
	if tag < 0 || count < 0 || tag >= count {
		return "", fmt.Errorf("Unit run sound Footstep tag %d is outside actual SDK count %d", tag, count)
	}
	return q.footstepName(tag)
}

func (sub *unitSubRuntime) initializeAudio(call unitSubCall) error {
	source, err := sub.audioSource(call)
	if err != nil {
		return err
	}
	if sub.fields.Flags&0x1000 == 0 {
		return errors.New("RunEnd did not follow the actual OR1000 store")
	}
	tag, err := call.queries.runEnd()
	if err != nil {
		return err
	}
	if source.prior.handle != 0 {
		if err = source.prior.stop(); err != nil {
			return err
		}
		if err = source.validate(call); err != nil {
			return err
		}
		sub.runEndHandle, sub.runEndOutput, sub.runEndRetired = 0, nil, nil
		source.prior = sub.runSoundLease()
	}
	name := "AS3D_UN_FOOT_UNIT"
	if tag != -1 {
		name, err = unitFootstepName(call.queries, tag)
		if err != nil {
			return err
		}
	}
	if err = source.validate(call); err != nil {
		return err
	}
	if sub.fields.Flags&0x800 != 0 {
		return nil
	}
	_, err = sub.dispatchSound(name, 0, call, unitSoundTokenTrace{}, nil)
	return err
}

func (sub *unitSubRuntime) startAudio(call unitSubCall) error {
	source, err := sub.audioSource(call)
	if err != nil {
		return err
	}
	if sub.fields.Flags&0x1000 != 0 {
		return errors.New("RunStart did not follow the actual clear1000 store")
	}
	tag, err := call.queries.runLoop()
	if err != nil {
		return err
	}
	if tag == -1 {
		return source.validate(call)
	}
	name, err := unitFootstepName(call.queries, tag)
	if err != nil {
		return err
	}
	if err = source.validate(call); err != nil {
		return err
	}
	voice, err := sub.dispatchSound(name, .25, call, unitSoundTokenTrace{}, nil)
	if err != nil {
		return err
	}

	sub.runEndHandle, sub.runEndOutput, sub.runEndRetired = voice.handle, voice.output, voice.retired
	return nil
}

func (sub *unitSubRuntime) soundCommand(command presentation.UnitTextCommand, call unitSubCall) error {

	observation := call.queries.host.unitSounds
	entry := observation.begin(sub, call, command)
	err := presentation.DispatchAnimationSoundTokens(command.Payload, func(name string) error {
		_, err := sub.dispatchSound(name, 0, call, observation.token(entry, name), &command.Event)
		return err
	})
	observation.end(entry, err)
	return err
}

func (sub *unitSubRuntime) dispatchSound(name string, fade float32, call unitSubCall, trace unitSoundTokenTrace, event *nap.CurrentAnimationEvent) (unitAudioLease, error) {
	source, err := sub.audioSource(call)
	if err != nil {
		trace.finish(err, false)
		return unitAudioLease{}, err
	}
	host := call.queries.host
	voice, err := host.dispatchEntitySound(name, fade, call.queries, entitySoundSource{
		origin:  soundOrigin{file: sub.file, kfm: sub.art.kfm, event: event},
		trace:   trace,
		hasRoot: source.root >= 0,
		locate: func() ([3]float32, error) {
			if err := source.locate(); err != nil {
				return [3]float32{}, err
			}
			return source.point, nil
		},
		validate: func() error { return source.validate(call) },
		observe:  host.observeUnitAudioContext,
	})
	return sub.finishObservedSoundDispatch(voice, err, host.output, trace)
}

func (sub *unitSubRuntime) finishSoundDispatch(voice unitAudioLease, err error) (unitAudioLease, error) {
	if err != nil {
		if voice.handle > 0 {
			if cleanup := voice.stop(); cleanup != nil {
				sub.audioDebt = append(sub.audioDebt, voice)
				return unitAudioLease{}, errors.Join(err, cleanup)
			}
		}
		return unitAudioLease{}, err
	}
	return voice, nil
}

func (host *services) observeUnitAudioContext(out *audio.Output) (audio.EntityContext, error) {
	if frame := host.unitFrame.activeFrame; frame != nil {
		p := audio.ListenerPose{FocusObserved: true}
		for axis := range p.Focus {
			p.Focus[axis] = float32(frame.Camera.Target[axis])
			p.Eye[axis] = float32(frame.Camera.Eye[axis])
			p.Right[axis] = float32(frame.Camera.Right[axis])
			p.Forward[axis] = float32(frame.Camera.Forward[axis])
		}
		return out.ObserveEntityCamera(p)
	}
	return out.ObserveEntityContext()
}
