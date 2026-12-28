// SPDX-License-Identifier: MIT
package nap

func (s *currentBoneLODState[AV, Skin]) copyNativeHeader(dst *currentBoneLODState[AV, Skin]) error {
	if s == nil || dst == nil {
		return unsupportedCurrent("BoneLOD native copy lacks source/destination")
	}
	dst.current, dst.numLODs = s.current, s.numLODs
	dst.source = s.source
	return nil
}

type currentBoneLODClone[AV, Skin comparable] struct {
	mapAV       func(AV) (AV, bool, error)
	cloneSkin   func(Skin) (Skin, error)
	processSkin func(Skin) error
	postLink    func() error
}

func (c currentBoneLODClone[AV, Skin]) mapped(object AV) (AV, error) {
	if c.mapAV == nil {
		return object, unsupportedCurrent("BoneLOD native clone lacks the physical clone map")
	}
	value, found, err := c.mapAV(object)
	if err != nil {
		return object, err
	}
	if found {
		return value, nil
	}
	return object, nil
}

func (s *currentBoneLODState[AV, Skin]) processNativeClone(dst *currentBoneLODState[AV, Skin], clone currentBoneLODClone[AV, Skin], memory currentBoneLODMemory[AV, Skin]) error {
	if s == nil || dst == nil {
		return unsupportedCurrent("BoneLOD native processing lacks source/destination")
	}
	if len(dst.nodes.slots) != 0 || dst.nodes.size != 0 || len(dst.shapes.slots) != 0 || dst.shapes.size != 0 || len(dst.tail) != 0 {
		return unsupportedCurrent("BoneLOD native processing requires fresh destination containers")
	}
	for i := 0; i < int(s.nodes.size); i++ {
		if i >= len(s.nodes.slots) {
			return unsupportedCurrent("BoneLOD clone node group exceeds its physical allocation")
		}
		group := s.nodes.slots[i]
		dst.nodes.slots = append(dst.nodes.slots, nil)
		dst.nodes.size++
		if group == nil {
			continue
		}
		dst.nodes.slots[i] = make([]AV, 0, len(group))
		for _, object := range group {
			mapped, err := clone.mapped(object)
			if err != nil {
				return err
			}
			dst.nodes.slots[i] = append(dst.nodes.slots[i], mapped)
		}
	}
	for i := 0; i < int(s.shapes.size); i++ {
		if i >= len(s.shapes.slots) {
			return unsupportedCurrent("BoneLOD clone shape group exceeds its physical allocation")
		}
		group := s.shapes.slots[i]
		dst.shapes.slots = append(dst.shapes.slots, nil)
		dst.shapes.size++
		if group == nil {
			continue
		}
		dst.shapes.slots[i] = make([]currentBoneLODPair[AV, Skin], 0, len(group))
		for _, source := range group {

			dst.shapes.slots[i] = append(dst.shapes.slots[i], currentBoneLODPair[AV, Skin]{})
			pair := &dst.shapes.slots[i][len(dst.shapes.slots[i])-1]
			if source.null || source.freed {
				return unsupportedCurrent("BoneLOD native process reached a NULL/freed source pair")
			}
			mapped, err := clone.mapped(source.shape)
			if err != nil {
				return err
			}
			pair.shape = mapped
			if clone.cloneSkin == nil {
				return unsupportedCurrent("BoneLOD clone lacks source Skin+08")
			}
			skin, err := clone.cloneSkin(source.skin)
			if err != nil {
				return err
			}
			if err := memory.assign(&pair.skin, skin); err != nil {
				return err
			}
			if clone.processSkin == nil {
				return unsupportedCurrent("BoneLOD clone lacks source Skin+28")
			}
			if err := clone.processSkin(source.skin); err != nil {
				return err
			}
		}
	}
	for _, object := range s.tail {
		mapped, err := clone.mapped(object)
		if err != nil {
			return err
		}
		dst.tail = append(dst.tail, mapped)
	}
	if clone.postLink != nil {
		return clone.postLink()
	}
	_, err := dst.postLink(memory)
	return err
}

func (s *currentBoneLODState[AV, Skin]) snapshot(mapAV func(AV) (AV, error), mapSkin func(Skin) (Skin, error)) (*currentBoneLODState[AV, Skin], error) {
	if s == nil {
		return nil, nil
	}
	if mapAV == nil || mapSkin == nil {
		return nil, unsupportedCurrent("BoneLOD snapshot lacks its existing owner graph remap")
	}
	out := *s
	if s.nodes.slots != nil {
		out.nodes.slots = make([][]AV, len(s.nodes.slots))
	}
	for i, g := range s.nodes.slots {
		if g == nil {
			continue
		}
		out.nodes.slots[i] = make([]AV, len(g))
		for j, p := range g {
			mapped, err := mapAV(p)
			if err != nil {
				return nil, err
			}
			out.nodes.slots[i][j] = mapped
		}
	}
	if s.shapes.slots != nil {
		out.shapes.slots = make([][]currentBoneLODPair[AV, Skin], len(s.shapes.slots))
	}
	for i, g := range s.shapes.slots {
		if g == nil {
			continue
		}
		out.shapes.slots[i] = make([]currentBoneLODPair[AV, Skin], len(g))
		for j, p := range g {
			shape, err := mapAV(p.shape)
			if err != nil {
				return nil, err
			}
			skin, err := mapSkin(p.skin)
			if err != nil {
				return nil, err
			}
			out.shapes.slots[i][j] = p
			out.shapes.slots[i][j].shape, out.shapes.slots[i][j].skin = shape, skin
		}
	}
	if s.tail != nil {
		out.tail = make([]AV, len(s.tail))
	}
	for i, p := range s.tail {
		mapped, err := mapAV(p)
		if err != nil {
			return nil, err
		}
		out.tail[i] = mapped
	}
	return &out, nil
}
