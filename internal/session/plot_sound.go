//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type plotSoundQueries struct {
	provider    gamecore.Provider
	host        *services
	binding     *entityBinding
	body        *terrain.PlotBody
	builder     *terrain.PlotCurrentBuilder
	incarnation uint32
	source      nap.CurrentActorSoundSource
	event       nap.CurrentAnimationEvent
}

func (q plotSoundQueries) check() error {
	if err := Check(q.provider); err != nil {
		return err
	}
	if q.host == nil || activeClient.Load().host != q.host || q.binding == nil || q.body == nil || q.binding.Kind != PlotParentEntity || q.binding.Serial == 0 || q.binding.PlotBody != q.body || q.body.Serial != q.binding.Serial || q.binding.plotCurrent != q.builder || q.builder == nil {
		return errors.New("Plot SOUND is outside its current Parent/builder lifetime")
	}
	holder := q.host.entities.plotHolders[q.binding.Serial]
	if holder == nil || q.host.entities.byHolder[holder] != q.binding || q.binding.sdk == 0 {
		return errors.New("Plot SOUND lost its actual SDK Plot allocation")
	}
	if !q.host.render.live || q.incarnation == 0 || q.host.render.epoch != q.incarnation {
		return errors.New("Plot SOUND has a stale renderer incarnation")
	}
	if len(q.binding.plotSoundDebt) != 0 {
		return errors.New("Plot SOUND retains an unfinished physical voice cleanup")
	}
	return q.builder.ValidateSoundSource(q.source, q.event)
}

func ReceivePlotSound(p gamecore.Provider, request terrain.PlotSoundRequest) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	b := h.entities.byHolder[h.entities.plotHolders[request.Serial]]
	if b == nil || b.Serial != request.Serial {
		return errors.New("Plot SOUND request has no current Parent allocation")
	}
	q := plotSoundQueries{provider: p, host: h, binding: b, body: b.PlotBody, builder: b.plotCurrent, incarnation: request.Incarnation, source: request.Source, event: request.Event}
	return h.receivePlotSound(q, request.Name, func(out *audio.Output) (audio.EntityContext, error) {
		return out.ObserveEntityCamera(request.Camera)
	})
}

func (h *services) plotConstructionSound(p gamecore.Provider, b *entityBinding, builder *terrain.PlotCurrentBuilder) terrain.PlotSoundReceiver {
	return func(source nap.CurrentActorSoundSource, event nap.CurrentAnimationEvent, name string) error {
		q := plotSoundQueries{provider: p, host: h, binding: b, body: b.PlotBody, builder: builder, incarnation: h.render.epoch, source: source, event: event}
		return h.receivePlotSound(q, name, func(out *audio.Output) (audio.EntityContext, error) { return out.ObserveEntityContext() })
	}
}

func (h *services) receivePlotSound(q plotSoundQueries, name string, observe func(*audio.Output) (audio.EntityContext, error)) error {
	if err := q.check(); err != nil {
		return err
	}
	source := entitySoundSource{
		origin:  soundOrigin{event: &q.event},
		hasRoot: true,
		locate: func() ([3]float32, error) {
			if err := q.check(); err != nil {
				return [3]float32{}, err
			}
			point := q.source.Position()
			for _, value := range point {
				if !unitSubFinite(value) {
					return [3]float32{}, errors.New("Plot SOUND has nonfinite stored BODY World")
				}
			}
			return point, nil
		},
		validate: q.check,
		observe:  observe,
	}
	queries := entitySoundSDKQueries{provider: q.provider, host: q.host, validateOwner: q.check}
	voice, err := h.dispatchEntitySound(name, 0, queries, source)
	if err != nil && voice.handle > 0 {
		if cleanup := voice.stop(); cleanup != nil {
			q.binding.plotSoundDebt = append(q.binding.plotSoundDebt, voice)
			return errors.Join(err, cleanup)
		}
	}

	return err
}

func (b *entityBinding) retirePlotSounds() error {
	for len(b.plotSoundDebt) != 0 {
		if err := b.plotSoundDebt[0].stop(); err != nil {
			return err
		}
		b.plotSoundDebt[0] = entityAudioLease{}
		b.plotSoundDebt = b.plotSoundDebt[1:]
	}
	return nil
}
