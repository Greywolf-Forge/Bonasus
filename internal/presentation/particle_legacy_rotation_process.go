// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (p *ParticleProcess) CurrentLegacyParticlePi() (float32, error) {
	g, known := p.Globals()
	if !known {
		return 0, errors.New("old Rotation lacks its executing particle process Pi")
	}
	return g.Pi, nil
}

func (p *ParticleProcess) CurrentLegacyParticleTwoPi() (float32, error) {
	g, known := p.Globals()
	if !known {
		return 0, errors.New("old Rotation lacks its executing particle process TwoPi")
	}
	return g.TwoPi, nil
}

func (p *ParticleProcess) CurrentLegacyParticleRotationAngle(at, last, speed, decoded float32) (float32, error) {
	if p == nil {
		return 0, errors.New("old Rotation has no executing particle process")
	}
	p.legacyRotationMu.Lock()
	defer p.legacyRotationMu.Unlock()
	cold := p.legacyRotationFlags&1 == 0
	if !legacyRotationFinite(float64(at)) || !legacyRotationFinite(float64(last)) ||
		!legacyRotationFinite(float64(speed)) || !legacyRotationFinite(float64(decoded)) {
		return 0, errors.New("legacy rotation: angle arithmetic must be finite")
	}
	wide := pc24.Add(pc24.Mul(pc24.Sub(float64(at), float64(last)), float64(speed)), float64(decoded))
	angle := float32(wide)
	if cold {
		pi, err := p.CurrentLegacyParticlePi()
		if err != nil {
			return 0, err
		}
		p.legacyRotationFlags |= 1
		if !legacyRotationFinite(float64(pi)) {
			return 0, errors.New("legacy rotation: pi must be finite during update")
		}
		p.legacyRotationThreshold = float32(pc24.Mul(float64(pi), 10))
	}
	if !legacyRotationFinite(wide) ||
		!legacyRotationFinite(float64(p.legacyRotationThreshold)) {
		return 0, errors.New("legacy rotation: invalid upper angle comparison")
	}
	if wide > float64(p.legacyRotationThreshold) {
		return 0, nil
	}
	period, err := p.CurrentLegacyParticleTwoPi()
	if err != nil {
		return 0, err
	}
	if !legacyRotationFinite(float64(period)) {
		return 0, errors.New("legacy rotation: positive wrap period must be finite")
	}
	if !(wide > float64(period)) {
		return angle, nil
	}
	const wrapLimit = 1 << 20
	for iterations := 0; ; iterations++ {
		period, err = p.CurrentLegacyParticleTwoPi()
		if err != nil {
			return 0, err
		}
		if !legacyRotationFinite(float64(period)) {
			return 0, errors.New("legacy rotation: negative wrap period must be finite")
		}
		before := wide
		wide = pc24.Sub(wide, float64(period))
		period, err = p.CurrentLegacyParticleTwoPi()
		if err != nil {
			return 0, err
		}
		if !legacyRotationFinite(wide) || !legacyRotationFinite(float64(period)) {
			return 0, errors.New("legacy rotation: invalid lower angle comparison")
		}
		if !(wide > float64(period)) {
			return float32(wide), nil
		}
		if wide == before {
			return 0, errors.New("legacy rotation: angle wrapping stalled")
		}
		if iterations+1 >= wrapLimit {
			return 0, errors.New("legacy rotation: angle wrap iteration limit exceeded")
		}
	}
}

func legacyRotationFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
