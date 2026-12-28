// SPDX-License-Identifier: MIT
package audio

type DirectLayer struct {
	Hit  bool
	Play Play
	Gain float32
}

type MovingLayer struct {
	DirectLayer
	Emitter [3]float32
}

type SoundscapeMix struct {
	Generation uint64
	Terrain    Play
	Gain       float32
	City       DirectLayer
	CityRatio  float32
}

type WorldMix struct {
	River, CityMusic, Goody DirectLayer
	Patrol                  MovingLayer
	Environment             SoundscapeMix
	Soundtrack              int32
	SoundtrackGain          float32
}

func (c *AmbientCamera) ObserveWorld(frame WorldMix) {
	c.world.Store(&frame)
}

type directVoice struct {
	script  Play
	handle  int32
	gain    float32
	blocked bool
}

type layerMixer struct {
	group      groupDriver
	start      func(Play) (int32, error)
	setGain    func(int32, float32) error
	place      func(int32, [3]float32) error
	stop       func(int32)
	replace    func(int32)
	soundtrack func(int32, float32) error
	report     func(Play, error)
}

func (v *directVoice) clear(stop func(int32)) {
	id := v.handle
	*v = directVoice{}
	if id != 0 {
		stop(id)
	}
}

func (v *directVoice) apply(m layerMixer, d DirectLayer) {
	if !d.Hit {
		v.clear(m.stop)
		return
	}
	if v.bind(m, d.Play) {
		v.updateGain(m, d.Gain)
	}
}

func (v *directVoice) follow(m layerMixer, d MovingLayer) {
	if !d.Hit {
		v.clear(m.replace)
		return
	}
	if v.handle == 0 && !v.bind(m, d.Play) {
		return
	}
	if err := m.place(v.handle, d.Emitter); err != nil {
		v.fail(m, err)
		return
	}
	v.updateGain(m, d.Gain)
}

func (v *directVoice) bind(m layerMixer, play Play) bool {
	if v.script != play {
		v.clear(m.replace)
		v.script = play
	}
	if v.blocked || play.ScriptID == "" {
		return false
	}
	if v.handle == 0 {
		id, err := m.start(play)
		if err == errBusMuted {
			return false
		}
		if err != nil || id == 0 {
			v.blocked = true
			if err != nil {
				m.report(play, err)
			}
			return false
		}
		v.handle, v.gain = id, 1
	}
	return true
}

func (v *directVoice) fail(m layerMixer, err error) {
	m.report(v.script, err)
	id := v.handle
	v.handle = 0
	v.blocked = true
	m.stop(id)
}

func (v *directVoice) updateGain(m layerMixer, gain float32) {
	if v.gain == gain {
		return
	}
	if err := m.setGain(v.handle, gain); err != nil {
		v.fail(m, err)
		return
	}
	v.gain = gain
}

type nearbyLayers struct {
	river, patrol, city, goody           directVoice
	ambientFrame, musicFrame, scoreFrame *WorldMix
	musicDisabled                        bool
}

func (c *WorldLayers) retired(id int32) {
	if id == c.handle {
		c.handle = 0
	}
	if id == c.near.patrol.handle {
		c.near.patrol.handle = 0
		if c.camera != nil {
			c.camera.patrolHeld.Store(false)
		}
	}
	for _, v := range [...]*directVoice{&c.near.river, &c.near.city, &c.near.goody} {
		if v.handle == id {
			v.handle = 0
		}
	}
}

func (c *WorldLayers) releaseMusic(stop func(int32)) {
	c.near.city.clear(stop)
	c.near.goody.clear(stop)
	if c.camera != nil {
		c.near.musicFrame = c.camera.world.Load()
	}
}

func (c *WorldLayers) musicGate(enabled bool, stop func(int32)) {
	if c.near.musicDisabled == !enabled {
		return
	}
	c.releaseMusic(stop)
	c.near.musicDisabled = !enabled
}

func (c *WorldLayers) nearby(m layerMixer) {
	if c.camera == nil || c.worldDisabled {
		return
	}
	f := c.camera.world.Load()
	if f == nil {
		return
	}
	if c.allowed && c.near.ambientFrame != f {
		c.near.ambientFrame = f

		if f.River.Hit {
			c.near.river.apply(m, f.River)
		}
		c.near.patrol.follow(m, f.Patrol)
		c.camera.patrolHeld.Store(c.near.patrol.handle != 0)
		if env, enabled := c.camera.Environment(); enabled && env.Generation == f.Environment.Generation {
			c.scapes.observeCity(m, f.Environment)
			c.camera.cityHeld.Store(c.scapes.city != nil)
		}
	}
	if !c.near.musicDisabled && c.near.musicFrame != f {
		c.near.musicFrame = f
		c.near.city.apply(m, f.CityMusic)
		c.near.goody.apply(m, f.Goody)
	}

	if prior := c.near.scoreFrame; prior != f {
		c.near.scoreFrame = f
		if f.Soundtrack > 0 && (prior == nil || f.Soundtrack != prior.Soundtrack || f.SoundtrackGain != prior.SoundtrackGain) {
			if err := m.soundtrack(f.Soundtrack, f.SoundtrackGain); err != nil {
				m.report(Play{}, err)
			}
		}
	}
}

func (c *WorldLayers) updateSoundscapes(m layerMixer, now float32) {
	if frame := c.near.ambientFrame; c.camera != nil && frame != nil {
		if env, enabled := c.camera.Environment(); enabled && env.Generation == frame.Environment.Generation {
			c.scapes.terrain(m, frame.Environment.Terrain, now)
		}
	}
	c.scapes.update(m, now)
}
