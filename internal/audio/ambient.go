package audio

import (
	"errors"
	"math"
	"sync/atomic"
)

var errBusMuted = errors.New("audio bus muted")

type AmbientCamera struct {
	frame       atomic.Uint64
	world       atomic.Pointer[WorldMix]
	patrolHeld  atomic.Bool
	cityHeld    atomic.Bool
	environment atomic.Uint64
}

func (c *AmbientCamera) NeedsPatrolScript() bool { return !c.patrolHeld.Load() }

func (c *AmbientCamera) NeedsCitySoundscape() bool { return !c.cityHeld.Load() }

func (c *AmbientCamera) Environment() (SoundscapeMix, bool) {
	g := c.environment.Load()
	return SoundscapeMix{Generation: g}, g&1 != 0
}

func (c *AmbientCamera) resetEnvironment(active bool) {
	if c == nil {
		return
	}
	g := (c.environment.Load() | 1) + 1
	if active {
		g++
	}
	c.environment.Store(g)
}

func (c *AmbientCamera) ObserveCloud(weight float32, ok bool) {
	if c == nil {
		return
	}
	if !ok || !(weight >= 0 && weight <= 1) {
		weight = -1
	}
	serial := uint32(c.frame.Load()>>32) + 1
	c.frame.Store(uint64(serial)<<32 | uint64(math.Float32bits(weight)))
}

func (o *Output) SetAmbienceAllowed(allowed bool) error {
	if !o.Ready() {
		return nil
	}
	ack := make(chan struct{})
	if !o.Submit(Command{Kind: AmbientGate, Ready: allowed, AmbientAck: ack}) {
		return errors.New("ambient output closed before profile callback")
	}
	select {
	case <-ack:
		return nil
	case <-o.done:
		return errors.New("ambient output closed during profile callback")
	}
}

type WorldLayers struct {
	near          nearbyLayers
	scapes        soundscapeMixer
	camera        *AmbientCamera
	script        Play
	handle        int32
	frame         uint64
	lastGain      float32
	blocked       bool
	allowed       bool
	worldDisabled bool
}

func (c *WorldLayers) releaseCloud(stop func(int32)) {
	if c.handle != 0 {
		stop(c.handle)
		c.handle = 0
	}
	c.blocked = false
	if c.camera != nil {
		c.frame = c.camera.frame.Load()
	}
}

func (c *WorldLayers) release(stop func(int32)) {
	c.releaseCloud(stop)
	c.near.river.clear(stop)
	c.near.patrol.clear(stop)
	c.scapes.clearAmbient(stop)
	if c.camera != nil {
		c.camera.cityHeld.Store(false)
		c.camera.patrolHeld.Store(false)
		c.near.ambientFrame = c.camera.world.Load()
	}
}

func (c *WorldLayers) gate(allowed bool, stop func(int32)) {
	if allowed == c.allowed {
		return
	}
	c.release(stop)
	c.allowed = allowed
	c.camera.resetEnvironment(c.allowed && !c.worldDisabled)
}

func (c *WorldLayers) ApplyGate(enabled bool, stop func(int32), request *VoiceRequest) {
	c.worldGate(enabled, stop)
	if request != nil {
		request.Complete(0, nil)
	}
}

func (c *WorldLayers) worldGate(enabled bool, stop func(int32)) {
	disabled := !enabled
	if c.worldDisabled == disabled {
		return
	}
	c.release(stop)
	c.releaseMusic(stop)
	c.worldDisabled = disabled
	c.camera.resetEnvironment(c.allowed && !c.worldDisabled)
}

func (c *WorldLayers) attach(camera *AmbientCamera, script Play, stop func(int32)) {
	c.release(stop)
	c.releaseMusic(stop)
	c.camera.resetEnvironment(false)
	c.near.ambientFrame, c.near.musicFrame, c.near.scoreFrame = nil, nil, nil
	c.camera, c.script, c.frame = camera, script, 0
	c.camera.resetEnvironment(c.allowed && !c.worldDisabled)
}

func (c *WorldLayers) step(start func(Play) (int32, error), gain func(int32, float32) error) error {
	if c.camera == nil || !c.allowed || c.worldDisabled || c.blocked || c.script.ScriptID == "" {
		return nil
	}
	frame := c.camera.frame.Load()
	if frame == 0 || frame == c.frame {
		return nil
	}
	c.frame = frame
	weight := math.Float32frombits(uint32(frame))
	if weight < 0 {
		return nil
	}
	if c.handle == 0 {
		id, err := start(c.script)
		if err == errBusMuted {
			return nil
		}
		if err != nil || id == 0 {
			c.blocked = true
			return err
		}

		c.handle, c.lastGain = id, 1
		return nil
	}
	if c.lastGain != weight {
		if err := gain(c.handle, weight); err != nil {
			return err
		}
		c.lastGain = weight
	}
	return nil
}
