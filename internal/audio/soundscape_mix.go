// SPDX-License-Identifier: MIT
package audio

import (
	"fmt"
	"slices"
)

type soundscapeMixer struct {
	slots                   [5]*soundscapeGroup
	current, previous, city *soundscapeGroup
	requested               Play
	terrainGain             float32
}

type soundscapeGroup struct {
	members         []soundscapeMember
	volume, current float32
	fade            groupFade
}

type soundscapeMember struct {
	play   Play
	handle int32
}

type groupFade struct {
	start, duration, from, to float32
}

type groupVoice struct {
	base, external float32
	playing        bool
}

type groupDriver struct {
	clips *Clips
	start func(Play) (int32, error)
	voice func(int32) (groupVoice, bool)
}

func (g *soundscapeGroup) level(now float32) (stop bool) {
	f := g.fade
	if f.duration <= 0 {
		return false
	}
	if now > f.start+f.duration {
		g.current = f.to
		g.fade = groupFade{}
		return f.to == 0
	}
	fraction := max(0, min(1, float64(now-f.start)/float64(f.duration)))
	g.current = float32(float64(f.from) + (float64(f.to)-float64(f.from))*fraction)
	return false
}

func (s *soundscapeMixer) stop(g *soundscapeGroup, stop func(int32)) {
	if g == nil {
		return
	}
	if s.city == g {
		s.city = nil
	}
	if s.current == g {
		s.current = nil
	}
	if s.previous == g {
		s.previous = nil
	}
	for i, held := range s.slots {
		if held == g {
			s.slots[i] = nil
			for _, member := range g.members {
				if member.handle != 0 {
					stop(member.handle)
				}
			}
			return
		}
	}
}

func (s *soundscapeMixer) clearAmbient(stop func(int32)) {
	s.stop(s.city, stop)
	s.stop(s.previous, stop)
	s.stop(s.current, stop)
	s.requested = Play{}
	s.terrainGain = 0
}

func (s *soundscapeMixer) clearAll(stop func(int32)) {
	s.clearAmbient(stop)
	for _, g := range s.slots {
		s.stop(g, stop)
	}
}

func (s *soundscapeMixer) acquire(m layerMixer, p Play, script *soundscapeScript) *soundscapeGroup {
	var g *soundscapeGroup
	for i, slot := range s.slots {
		if slot == nil {
			g = &soundscapeGroup{}
			s.slots[i] = g
			break
		}
	}
	if g == nil {
		m.report(p, contentRefusal{fmt.Errorf("all %d soundscape instances in use", len(s.slots))})
		return nil
	}

	for i, ch := range script.elements {
		if ch.err != nil {
			m.report(p, contentRefusal{fmt.Errorf("element %d: %w", i, ch.err)})
			continue
		}
		h, err := m.group.start(ch.play)
		if err != nil {
			if err != errBusMuted {
				m.report(ch.play, err)
			}
			continue
		}
		if h != 0 {
			g.members = append(g.members, soundscapeMember{ch.play, h})
		}
	}

	slices.SortStableFunc(g.members, func(a, b soundscapeMember) int { return int(a.play.Category - b.play.Category) })
	return g
}

func (g *soundscapeGroup) init(m layerMixer, volume float32) {
	g.current, g.volume = volume, volume
	g.apply(m, volume, groupInit)
}

type groupStage uint8

const (
	groupInit groupStage = iota
	groupReplace
	groupUpdate
)

func (g *soundscapeGroup) apply(m layerMixer, volume float32, phase groupStage) {
	g.volume = volume
	for i := range g.members {
		member := &g.members[i]
		if member.handle == 0 {
			continue
		}
		v, live := m.group.voice(member.handle)
		if !live {
			member.handle = 0
			continue
		}
		var external float32
		switch phase {
		case groupInit:
			external = v.base * volume
		case groupReplace:

			if v.playing {
				continue
			}
			external = v.external * volume
		case groupUpdate:
			if !v.playing {
				continue
			}
			external = float32(float64(g.current) * float64(volume) * float64(v.base))
		}
		if v.external == external {
			continue
		}
		if err := m.setGain(member.handle, external); err != nil {
			m.report(member.play, err)
			m.stop(member.handle)
			member.handle = 0
		}
	}
}

func (s *soundscapeMixer) direct(m layerMixer, p Play) *soundscapeGroup {
	script, err := m.group.clips.soundscape(p)
	if err != nil {
		m.report(p, contentRefusal{err})
		return nil
	}
	g := s.acquire(m, p, script)
	if g != nil {
		g.init(m, float32(script.volume.sample(m.group.clips))*.01)
	}
	return g
}

func (s *soundscapeMixer) observeCity(m layerMixer, frame SoundscapeMix) {
	d := frame.City
	s.terrainGain = frame.Gain
	if !d.Hit {
		s.stop(s.city, m.stop)
		return
	}
	if s.city == nil && d.Play.ScriptID != "" {
		s.city = s.direct(m, d.Play)
	}
	if s.city != nil {
		s.city.apply(m, d.Gain, groupReplace)
		s.terrainGain *= frame.CityRatio
	}
}

func (s *soundscapeMixer) terrain(m layerMixer, p Play, now float32) {
	if p.ScriptID == "" || p == s.requested {
		return
	}
	s.requested = p
	script, err := m.group.clips.soundscape(p)
	if err != nil {
		m.report(p, contentRefusal{err})
		return
	}
	volume := float32(script.volume.sample(m.group.clips)) * .01
	s.stop(s.previous, m.stop)
	s.previous, s.current = s.current, nil
	g := s.acquire(m, p, script)
	if g == nil {
		s.stop(s.previous, m.stop)
		return
	}
	g.init(m, volume)
	s.current = g
	g.current = 0
	g.fade = groupFade{start: now, duration: .5, to: volume}
	if old := s.previous; old != nil {
		old.fade = groupFade{start: now, duration: 1, from: old.current}
	}
	s.replace(m, volume*s.terrainGain)
}

func (s *soundscapeMixer) replace(m layerMixer, level float32) {
	for _, g := range [...]*soundscapeGroup{s.current, s.previous} {
		if g != nil {
			g.apply(m, level, groupReplace)
		}
	}
}

func (s *soundscapeMixer) update(m layerMixer, now float32) {
	s.replace(m, s.terrainGain)
	for _, g := range s.slots {
		if g == nil {
			continue
		}
		if g.level(now) {
			s.stop(g, m.stop)
			continue
		}
		g.apply(m, g.volume, groupUpdate)
	}
}
