// SPDX-License-Identifier: MIT
package nap

func (p *EffectIssuer) readCurrentProcessPlaneNormal() (NIFVec3, error) {
	if p == nil || p.next.Load() < 1 {
		return NIFVec3{}, unsupportedCurrent("plane normal requires an active process")
	}
	return p.ConstructionProfile().PlaneNormal, nil
}

func (s *CurrentTree) ReadCurrentProcessPlaneNormal() (NIFVec3, error) {
	if s == nil {
		return NIFVec3{}, unsupportedCurrent("plane normal requires a scene tree")
	}
	return s.effects.readCurrentProcessPlaneNormal()
}

type CurrentProcessBasis struct {
	X, Y, Z NIFVec3
}

func (p *EffectIssuer) readCurrentProcessBasis() (CurrentProcessBasis, error) {
	if p == nil || p.next.Load() < 1 {
		return CurrentProcessBasis{}, unsupportedCurrent("coordinate axes require an active process")
	}
	profile := p.ConstructionProfile()
	return CurrentProcessBasis{X: profile.PlaneNormal, Y: profile.BasisY, Z: profile.BasisZ}, nil
}

func (s *CurrentTree) ReadCurrentProcessBasis() (CurrentProcessBasis, error) {
	if s == nil {
		return CurrentProcessBasis{}, unsupportedCurrent("coordinate axes require a scene tree")
	}
	return s.effects.readCurrentProcessBasis()
}
