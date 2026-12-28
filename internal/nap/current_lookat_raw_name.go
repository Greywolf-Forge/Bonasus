// SPDX-License-Identifier: MIT
package nap

func (v *currentPhysicalLookAt) observeRawName(pending bool) {
	v.ownedName, v.nameSize, v.namePending = nil, 0, pending
	p := v.rawName
	if p == nil || p.freed {
		return
	}
	if p.capacity != 0 {
		v.nameSize = p.capacity - 1
	}
	known := p.known
	if uint64(len(known)) > uint64(v.nameSize) {
		known = known[:v.nameSize]
	}
	v.ownedName = append([]byte{}, known...)
}

func (p *currentTransformInterpolator) liveLookAtBody() (*currentPhysicalLookAt, error) {
	if p == nil || p.life.kind != "NiLookAtInterpolator" || p.life.terminal || p.life.retired ||
		p.life.snapshot || p.lookAt == nil || p.lookAt.state.physical != p {
		return nil, unsupportedCurrent("LookAt has no live physical receiver")
	}
	return p.lookAt, nil
}

type currentLookAtNameLocation struct {
	physical *currentTransformInterpolator
	body     *currentPhysicalLookAt
}

func (l currentLookAtNameLocation) live() error {
	fresh, err := l.physical.liveLookAtBody()
	if err != nil {
		return err
	}
	if fresh != l.body {
		return unsupportedCurrent("LookAt Name Load lost its captured physical location")
	}
	return nil
}
func (l currentLookAtNameLocation) read() (*currentRawCString, error) {
	if err := l.live(); err != nil {
		return nil, err
	}
	return l.body.rawName, nil
}
func (l currentLookAtNameLocation) write(value *currentRawCString) error {
	if err := l.live(); err != nil {
		return err
	}
	l.body.rawName = value
	return nil
}

func (s *currentSourceStream) saveLookAt(p *currentTransformInterpolator) error {
	v, err := p.liveLookAtBody()
	if err != nil {
		return err
	}
	guard := func() error {
		fresh, err := p.liveLookAtBody()
		if err != nil {
			return err
		}
		if fresh != v {
			return unsupportedCurrent("LookAt Save lost its captured physical receiver")
		}
		return nil
	}
	if err := s.saveU16(v.flags); err != nil {
		return err
	}
	if err := guard(); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{av: v.aim}); err != nil {
		return err
	}
	if err := guard(); err != nil {
		return err
	}
	if err := s.saveRawCString(v.rawName); err != nil {
		return err
	}
	if err := s.savePoseWithReadGuard(&v.state.value, guard); err != nil {
		return err
	}
	for i := range v.children {
		if err := guard(); err != nil {
			return err
		}
		if err := s.saveLink(v.children[i].value); err != nil {
			return err
		}
	}
	return nil
}
