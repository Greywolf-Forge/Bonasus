// SPDX-License-Identifier: MIT
package nap

type CurrentGlobeViewInputs struct {
	ActiveTeam    func() (int32, error)
	Configuration func(team int32, stars *uint8) (round uint8, err error)
	IsWrap        func() (uint8, error)
	WrapX, WrapY  func() (bool, error)
}

func (in CurrentGlobeViewInputs) toroidal() (bool, error) {
	if in.WrapX == nil {
		return false, unsupportedCurrent("globe view: missing horizontal wrap query")
	}
	x, err := in.WrapX()
	if err != nil || !x {
		return false, err
	}
	if in.WrapY == nil {
		return false, unsupportedCurrent("globe view: missing vertical wrap query")
	}
	return in.WrapY()
}

func (in CurrentGlobeViewInputs) wrapByte() (uint8, error) {
	if in.IsWrap == nil {
		return 0, unsupportedCurrent("globe view: missing map wrap query")
	}
	return in.IsWrap()
}

func (g *CurrentGlobe) ViewConfiguration(stars *uint8, in CurrentGlobeViewInputs) (uint8, error) {
	if err := g.physicalBytesAdmit(); err != nil {
		return 0, err
	}
	if g.byte4 == 0 {
		if stars == nil {
			return 0, unsupportedCurrent("globe view: starfield output is missing")
		}
		*stars = 1
		round, err := in.wrapByte()
		if err != nil {
			return 0, err
		}
		torus, err := in.toroidal()
		if err != nil {
			return 0, err
		}
		if torus {
			return 0, nil
		}
		return round, nil
	}
	if in.ActiveTeam == nil {
		return 0, unsupportedCurrent("globe view: missing active team")
	}
	team, err := in.ActiveTeam()
	if err != nil {
		return 0, err
	}
	if in.Configuration == nil {
		return 0, unsupportedCurrent("globe view: missing configuration")
	}
	if stars == nil {
		return 0, unsupportedCurrent("globe view: configured starfield has no output")
	}
	round, err := in.Configuration(team, stars)
	if err != nil {
		return 0, err
	}
	torus, err := in.toroidal()
	if err != nil {
		return 0, err
	}
	if torus {
		caps, err := g.BorrowDrawAV(CurrentGlobeDrawCaps)
		if err != nil {
			return 0, err
		}
		state, err := currentAVLifetimeOf(caps.node)
		if err != nil {
			return 0, err
		}
		if state.terminal {
			return 0, unsupportedCurrent("globe view: cap node is awaiting release")
		}
		caps.node.flags |= 1
		round = 0
		*stars = 0
	}
	wrap, err := in.wrapByte()
	if err != nil {
		return 0, err
	}
	if wrap == 0 {
		*stars = 0
		return 0, nil
	}
	return round, nil
}
