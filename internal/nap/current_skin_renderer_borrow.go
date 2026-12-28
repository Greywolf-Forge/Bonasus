// SPDX-License-Identifier: MIT
package nap

import "errors"

var ErrCurrentSkinDrawRetired = errors.New("CURRENT Skin draw passed its renderer retirement")

type CurrentSkinRendererBorrow struct{ owner *currentSkinLifetime }

func (b CurrentSkinRendererBorrow) Admit() error {
	if b.owner == nil || (b.owner.kind != "NiSkinInstance" && b.owner.kind != "NiSkinPartition") {
		return unsupportedCurrent("Skin renderer borrow lacks its physical constructor")
	}
	if b.owner.rendererDrawClosed.Load() {
		return ErrCurrentSkinDrawRetired
	}
	return nil
}

func (b CurrentSkinRendererBorrow) SameOwner(other CurrentSkinRendererBorrow) bool {
	return b.owner != nil && b.owner == other.owner
}

func (l *currentSkinLifetime) physicalOwner() *currentSkinLifetime {
	if l == nil {
		return nil
	}
	if l.snapshot {
		return l.physical
	}
	return l
}

func currentSkinRendererBorrow(l *currentSkinLifetime) CurrentSkinRendererBorrow {
	return CurrentSkinRendererBorrow{owner: l.physicalOwner()}
}

func (r CurrentSkinReference) RendererBorrow() CurrentSkinRendererBorrow {
	if r.state == nil {
		return CurrentSkinRendererBorrow{}
	}
	return currentSkinRendererBorrow(r.state.current)
}

func (r CurrentSkinPartitionReference) RendererBorrow() CurrentSkinRendererBorrow {
	if r.state == nil {
		return CurrentSkinRendererBorrow{}
	}
	return currentSkinRendererBorrow(r.state.current)
}

func (s *CurrentTree) SkinRendererBorrow(handle *CurrentSkinInstance) (CurrentSkinRendererBorrow, error) {
	if s == nil || handle == nil || s.skins[handle] == nil {
		return CurrentSkinRendererBorrow{}, errors.New("Skin renderer handle is outside the applied owner's bank")
	}
	return currentSkinRendererBorrow(s.skins[handle].current), nil
}

func (s *CurrentTree) SkinPartitionRendererBorrow(handle *CurrentSkinInstance) (CurrentSkinRendererBorrow, error) {
	if s == nil || handle == nil || s.skins[handle] == nil {
		return CurrentSkinRendererBorrow{}, errors.New("Skin partition handle is outside the applied owner's bank")
	}
	p := s.skins[handle].partition
	if p == nil {
		return CurrentSkinRendererBorrow{}, unsupportedCurrent("Skin renderer borrow has no current Partition")
	}
	return currentSkinRendererBorrow(p.current), nil
}
