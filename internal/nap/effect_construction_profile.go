// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type EffectConstructionProfile struct {
	MathPi               float32
	AVOrigin             NIFVec3
	TextureMatrix        [9]float32
	PlaneNormal          NIFVec3
	BasisY               NIFVec3
	BasisZ               NIFVec3
	FoWMatrix            [9]float32
	TrailUV              NIFVec2
	TrailColor           NIFVec3
	ParticleInitialColor NIFVec4
	BoneLODOverride      int32
}

func initialEffectConstructionProfile() EffectConstructionProfile {
	return EffectConstructionProfile{
		TextureMatrix:        [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1},
		PlaneNormal:          NIFVec3{X: 1},
		BasisY:               NIFVec3{Y: 1},
		BasisZ:               NIFVec3{Z: 1},
		TrailColor:           NIFVec3{X: 1, Y: 1, Z: 1},
		ParticleInitialColor: NIFVec4{X: 1, Y: 1, Z: 1, W: 1},
		BoneLODOverride:      -1,
	}
}

func (p *EffectIssuer) ConstructionProfile() EffectConstructionProfile {
	p.profileMu.RLock()
	defer p.profileMu.RUnlock()
	return p.profile
}

func (p *EffectIssuer) SetConstructionProfile(profile EffectConstructionProfile) error {
	if p == nil || p.next.Load() < 1 {
		return errors.New("construction profile has no initialized process owner")
	}
	p.profileMu.Lock()
	p.profile = profile
	p.profileMu.Unlock()
	return nil
}

func (p *EffectIssuer) NewCurrentTree(clock *InlineTimeCache) *CurrentTree {
	if p == nil || p.next.Load() < 1 {
		return nil
	}
	tree := NewCurrentTree(clock)
	tree.effects = p
	return tree
}

func (s *CurrentTree) constructionProfile() EffectConstructionProfile {
	if s.effects != nil {
		return s.effects.ConstructionProfile()
	}

	return initialEffectConstructionProfile()
}

func newCurrentAV(profile EffectConstructionProfile) *plotCurrentAV {

	transform := plotIdentity()
	transform.Translation = [3]float32{profile.AVOrigin.X, profile.AVOrigin.Y, profile.AVOrigin.Z}
	return &plotCurrentAV{source: -1, parent: -1, local: transform, world: transform,
		bound: lsystem.SceneBound{Center: transform.Translation}, flags: 0x10}
}
