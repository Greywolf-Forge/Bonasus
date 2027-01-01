// SPDX-License-Identifier: MIT
package nap

import "errors"

type KFMPlayback struct {
	play    *Playback
	actor   *CurrentActor
	idle    uint16
	targets []*currentManagedTarget
}

type playbackChannel struct {
	node                     int
	property, controller, id string
}

func (m *KFMManager) PlayAction(actionID, idleID uint16, load func(uint16) (*Clip, error)) (*KFMPlayback, error) {
	if m == nil || load == nil || actionID == idleID {
		return nil, errors.New("KFM playback requires a manager and two actions")
	}
	a := newCurrentActorState()
	a.definition = m
	a.currentActorManager = &currentActorManager{actor: a, currentControllerBank: &currentControllerBank{actor: a}}
	p := &KFMPlayback{actor: a, idle: idleID}
	channels := make(map[playbackChannel]*currentManagedController)
	bind := func(s *currentActorSequence) error {
		c := s.clip
		if c == nil || c.rig == nil || c.sequence == nil || c.currentInputs || c.hasMorph || len(c.emitters) != 0 {
			return unsupportedCurrent("detached KFM playback requires pose tracks")
		}
		if p.play == nil {
			p.play = c.Instance()
		} else if c.rig != p.play.clip.rig || c.master != p.play.clip.master {
			return errors.New("KFM playback actions require the same rig and master")
		}
		for i := range c.bindings {
			b := &c.bindings[i]
			if err := b.validatePlayback(p.play.Mesh); err != nil {
				return err
			}
			k := playbackChannel{b.node, b.propertyKind, b.controllerKind, b.controllerID}
			producer, found := channels[k]
			if !found {
				producer = &currentManagedController{source: len(p.targets)}
				channels[k] = producer
			}
			a.bindTarget(s, producer, 0, b.node, b)
			if !found {
				p.targets = append(p.targets, &producer.targets[0])
			}
			if b.uv != nil && c != p.play.clip {
				p.play.Mesh.ownTexture(b.uv.property)
			}
		}
		return nil
	}
	bindID := func(id uint16) error {
		if a.sequence(id) != nil {
			return nil
		}
		c, err := load(id)
		if err != nil {
			return err
		}
		return a.loadClip(id, c, bind)
	}
	if err := bindID(actionID); err != nil {
		return nil, err
	}
	if err := bindID(idleID); err != nil {
		return nil, err
	}
	edge, found, err := a.sourceEdge(actionID, idleID)
	if err != nil {
		return nil, err
	}
	if found && edge.Kind == 3 {
		for _, record := range edge.Records {
			if err := bindID(uint16(record[0])); err != nil {
				return nil, err
			}
		}
	}
	if _, err := a.RegisterEvent(CurrentEventRegistration{Kind: CurrentTextEvent, Sequence: actionID, Text: "end"}); err != nil {
		return nil, err
	}
	if err := a.RequestSequence(actionID); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *KFMPlayback) Mesh() *Pose { return p.play.Mesh }

func (p *KFMPlayback) onEnd(_ CurrentAnimationEvent) error { return p.actor.RequestSequence(p.idle) }

func (p *KFMPlayback) sampleNodes(seconds float64) error {

	if seconds < 0 || float32(seconds) < p.actor.actorNow {
		return errors.New("KFM playback cannot rewind a live actor")
	}
	if float32(seconds) == p.actor.actorNow && p.actor.hasPublishedInputs() {
		return nil
	}
	if err := p.actor.AdvanceWithReceiver(seconds, p.onEnd); err != nil {
		return err
	}
	if err := p.actor.Publish(seconds); err != nil {
		return err
	}
	for _, target := range p.targets {
		if target.blend.count == 0 {
			continue
		}
		if err := p.play.sampleBlendedTrack(target.track, target.blend, float32(seconds)); err != nil {
			return err
		}
	}
	return nil
}

func (p *Playback) sampleBlendedTrack(track *trackBinding, blend *currentBlend, now float32) error {
	switch {
	case track.scalar != nil:
		v, ok, err := blend.sampleFloat(now, func(b *trackBinding, t float32) (float32, bool, error) { return b.scalar.sample(t) })
		if err != nil || !ok {
			return err
		}
		return p.applyScalar(track, v)
	case track.color != nil:
		color, ok, err := blend.samplePoint3(now, func(b *trackBinding, t float32) ([3]float32, bool, error) {
			v, err := b.color.sample(t)
			return v, err == nil, err
		})
		if err != nil || !ok {
			return err
		}
		if prop := p.Mesh.materials[track.material]; prop != nil {
			track.color.store(prop, color)
		}
		return nil
	}
	n, ok := p.nodes[track.node]
	if !ok {
		r := &p.Mesh.rig.geometry.Walk.Records[track.node]
		n = PoseNode{Local: *r.Local, Hidden: p.Mesh.avHidden(track.node, r.Flags)}
	}
	switch track.controllerKind {
	case "NiVisController":
		visible, ok, err := blend.sampleBool(now, (*trackBinding).sampleVisibility)
		if err != nil || !ok {
			return err
		}
		n.Hidden = visible == 0
		p.Mesh.writeCutVisibility(track.node, n.Hidden)
	case "NiTransformController":
		raw, ok, err := blend.sampleTransform(now, func(b *trackBinding, t float32) (KFTransform, bool, error) { return b.sampleRawTransform(t, channel) })
		if err != nil || !ok {
			return err
		}
		if err := applyRawTransform(&n, raw); err != nil {
			return err
		}
	default:
		return unsupportedCurrent("unbound pose controller %q", track.controllerKind)
	}
	p.nodes[track.node] = n
	return nil
}
