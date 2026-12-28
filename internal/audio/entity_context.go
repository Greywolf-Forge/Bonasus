// SPDX-License-Identifier: MIT
package audio

import "errors"

type EntityContext struct {
	output   *Output
	pose     ListenerPose
	mapReady bool
}

func (o *Output) ObserveEntityContext() (EntityContext, error) {
	if !o.Ready() {
		return EntityContext{}, ErrOutputClosed
	}
	p := o.pose.Load()
	if p == nil {
		return EntityContext{}, errors.New("entity sound has no observed applied camera")
	}
	return o.ObserveEntityCamera(*p)
}

func (o *Output) ObserveEntityCamera(p ListenerPose) (EntityContext, error) {
	if !o.Ready() {
		return EntityContext{}, ErrOutputClosed
	}
	if !p.FocusObserved {
		return EntityContext{}, errors.New("entity sound has no observed logical camera focus")
	}
	for _, vector := range [4][3]float32{p.Focus, p.Eye, p.Right, p.Forward} {
		for _, x := range vector {
			if !isFiniteSpatial(x) {
				return EntityContext{}, errors.New("nonfinite observed entity camera")
			}
		}
	}
	return EntityContext{output: o, pose: p}, nil
}

func (c EntityContext) WithMap(m SpatialMap) (EntityContext, error) {
	if c.output == nil || !c.pose.FocusObserved {
		return EntityContext{}, errors.New("entity map has no actual camera owner")
	}
	if err := m.validate(); err != nil {
		return EntityContext{}, err
	}
	c.pose.Width, c.pose.Height = int(m.Width), int(m.Height)
	c.pose.WrapX, c.pose.WrapY, c.pose.PlotSize = m.WrapX, m.WrapY, m.PlotSize
	c.mapReady = true
	return c, nil
}

func (c EntityContext) InRange(source [3]float32) (bool, error) {
	if c.output == nil || !c.mapReady {
		return false, errors.New("entity range has no observed camera/map context")
	}
	m := SpatialMap{Width: int32(c.pose.Width), Height: int32(c.pose.Height), WrapX: c.pose.WrapX, WrapY: c.pose.WrapY, PlotSize: c.pose.PlotSize}
	allowed, _, err := entitySoundRange(source, c.pose.Focus, m)
	return allowed, err
}

func validateEntityStart(script Play, fadeInSeconds float32) error {
	if script.Category != TwoD && script.Category != ThreeD {
		return errors.New("entity sound requires an actual 2D or 3D script")
	}
	if !validFade(fadeInSeconds) {
		return errors.New("entity sound fade outside the finite audio clock range")
	}
	return nil
}

type EntityStart struct {
	Handle  int32
	Retired <-chan struct{}
	NoVoice string
}

func (o *Output) StartEntityObserved(script Play, fadeInSeconds float32, context *EntityContext) (EntityStart, error) {
	if err := validateEntityStart(script, fadeInSeconds); err != nil {
		return EntityStart{}, err
	}
	if script.Category == ThreeD && context == nil {
		return EntityStart{}, errors.New("entity 3D start lacks its admitted context")
	}
	if context != nil && (context.output != o || !context.mapReady) {
		return EntityStart{}, errors.New("entity start crossed its observed audio/camera/map owner")
	}
	retired := make(chan struct{})
	result := o.startVoiceAt(StartEntityVoice, script, fadeInSeconds, retired, context)
	start := EntityStart{Handle: result.handle}
	if result.err == nil {
		if result.handle == 0 {
			start.NoVoice = result.reason.label()
		} else {
			start.Retired = retired
		}
	}
	return start, result.err
}
