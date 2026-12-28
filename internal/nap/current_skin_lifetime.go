// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"sync/atomic"
)

type currentSkinLifetime struct {
	kind                                string
	references                          uint32
	terminal, retired, snapshot, loaded bool
	phase                               uint8
	issuer                              *EffectIssuer

	rendererTerminal   atomic.Bool
	rendererDrawClosed atomic.Bool
	physical           *currentSkinLifetime
}

func (l *currentSkinLifetime) retain() error {
	if l == nil || l.snapshot || l.terminal || l.references == math.MaxUint32 {
		return unsupportedCurrent("Skin retain lacks a live physical allocation")
	}
	l.references++
	return nil
}
func (l *currentSkinLifetime) release(destroy func() error) error {
	if l == nil || l.snapshot {
		return unsupportedCurrent("Skin release lacks a physical allocation")
	}
	if l.retired {
		return nil
	}
	if !l.terminal {
		if l.references == 0 {
			return errors.New("Skin reference underflow")
		}
		l.references--
		if l.references != 0 {
			return nil
		}
		l.terminal = true

		l.rendererTerminal.Store(true)
	}
	return destroy()
}
func (l *currentSkinLifetime) observation() *currentSkinLifetime {
	if l == nil {
		return nil
	}

	return &currentSkinLifetime{
		kind: l.kind, terminal: l.terminal, retired: l.retired,
		snapshot: true, loaded: l.loaded, phase: l.phase, issuer: l.issuer,
		physical: l.physicalOwner(),
	}
}

func (p *EffectIssuer) SetSkinRetirement(retire func(CurrentSkinReference) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.skinRetirement = retire
	p.profileMu.Unlock()
}
func (p *EffectIssuer) SetSkinPartitionRetirement(retire func(CurrentSkinPartitionReference) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.skinPartitionRetirement = retire
	p.profileMu.Unlock()
}

type CurrentSkinReference struct{ state *currentSkinState }

func (r CurrentSkinReference) IsNull() bool { return r.state == nil }
func (r CurrentSkinReference) Instance() *CurrentSkinInstance {
	if r.state == nil {
		return nil
	}
	return r.state.identity
}
func (r CurrentSkinReference) Retain() error {
	if r.state == nil {
		return nil
	}
	return r.state.current.retain()
}
func (r CurrentSkinReference) Release() error {
	if r.state == nil {
		return nil
	}
	return r.state.release()
}
func (r CurrentSkinReference) ReferenceCount() (uint32, bool) {
	if r.state == nil || r.state.current == nil || r.state.current.snapshot {
		return 0, false
	}
	return r.state.current.references, true
}
func (r CurrentSkinReference) Partition() CurrentSkinPartitionReference {
	if r.state == nil {
		return CurrentSkinPartitionReference{}
	}
	return CurrentSkinPartitionReference{r.state.partition}
}

type CurrentSkinPartitionReference struct{ state *currentSkinPartition }

func (r CurrentSkinPartitionReference) IsNull() bool { return r.state == nil }
func (r CurrentSkinPartitionReference) Retain() error {
	if r.state == nil {
		return nil
	}
	return r.state.current.retain()
}
func (r CurrentSkinPartitionReference) Release() error {
	if r.state == nil {
		return nil
	}
	return r.state.release()
}
func (r CurrentSkinPartitionReference) ReferenceCount() (uint32, bool) {
	if r.state == nil || r.state.current == nil || r.state.current.snapshot {
		return 0, false
	}
	return r.state.current.references, true
}
func (s *CurrentTree) SkinReference(handle *CurrentSkinInstance) (CurrentSkinReference, error) {
	state, err := s.currentSkin(handle)
	if err != nil {
		return CurrentSkinReference{}, err
	}
	if state.current == nil || state.current.snapshot || state.current.terminal {
		return CurrentSkinReference{}, unsupportedCurrent("Skin reference lacks a live physical owner")
	}
	return CurrentSkinReference{state}, nil
}
func (s *CurrentTree) GeometrySkinReference(object int) (CurrentSkinReference, error) {
	if !s.valid(object) || s.nodes[object].geometry == nil || s.nodes[object].effectSnapshot {
		return CurrentSkinReference{}, unsupportedCurrent("Skin reference requires physical Geometry")
	}
	return CurrentSkinReference{s.nodes[object].geometry.skin}, nil
}

type CurrentSkinSlot struct {
	state                   *currentSkinState
	pendingRetain, released bool
}

func (s *CurrentSkinSlot) Borrow() CurrentSkinReference {
	if s == nil || s.released {
		return CurrentSkinReference{}
	}
	return CurrentSkinReference{s.state}
}
func (s *CurrentSkinSlot) Set(r CurrentSkinReference) error {
	if s == nil {
		return errors.New("nil Skin slot")
	}
	if s.pendingRetain {
		if s.state != r.state {
			return errors.New("Skin slot must finish its exact pending retain")
		}
		if err := r.Retain(); err != nil {
			return err
		}
		s.pendingRetain = false
		return nil
	}
	if r.state != nil && (r.state.current == nil || r.state.current.terminal || r.state.current.snapshot) {
		return unsupportedCurrent("Skin assignment requires a live physical input")
	}
	if s.state == r.state && !s.released {
		return nil
	}
	if !s.released {
		if err := (CurrentSkinReference{s.state}).Release(); err != nil {
			return err
		}
	}
	s.state, s.released = r.state, false
	if r.state != nil {
		s.pendingRetain = true
		if err := r.Retain(); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}
func (s *CurrentSkinSlot) Clear() error { return s.Set(CurrentSkinReference{}) }
func (s *CurrentSkinSlot) Release() error {
	if s == nil || s.released {
		return nil
	}
	if s.pendingRetain {
		return errors.New("Skin slot must finish pending retain before release")
	}
	if err := (CurrentSkinReference{s.state}).Release(); err != nil {
		return err
	}
	s.released = true
	return nil
}

func RetireCurrentSkinRendererCache(r CurrentSkinReference) error {
	if err := r.BeginRendererRetirement(); err != nil {
		return err
	}
	state := r.state
	cache := state.cache
	if cache == nil {
		return unsupportedCurrent("Skin renderer retirement lacks its constructed physical cache")
	}

	storage := currentSkinPaletteGoStorage{}
	cache.complete = false
	storage.release(cache.palette)
	cache.capacity, cache.format, cache.palette = 0, 4, nil
	storage.release(cache.world)
	cache.world = nil
	return nil
}

func RetireUnresidentCurrentSkinPartition(r CurrentSkinPartitionReference) error {
	resources, err := r.rendererRetirementResources()
	if err != nil {
		return err
	}

	for _, resident := range resources {
		if resident != nil {
			return unsupportedCurrent("cached skin partition requires renderer resources")
		}
	}
	return nil
}

func (s *currentSkinState) release() error {
	if s == nil {
		return nil
	}
	if s.dataPendingRetain || s.partitionPendingRetain {
		return errors.New("Skin terminal must finish its exact pending member retain")
	}
	return s.current.release(func() error {
		life := s.current
		if life.phase == 0 {
			s.bonesFreed = true
			life.phase = 1
		}
		if life.phase == 1 {
			if life.issuer == nil {
				return unsupportedCurrent("Skin terminal has no process renderer observation")
			}
			life.issuer.profileMu.RLock()
			callback := life.issuer.skinRetirement
			life.issuer.profileMu.RUnlock()
			if callback == nil {
				return unsupportedCurrent("renderer cannot release skin resources")
			}
			if err := callback(CurrentSkinReference{s}); err != nil {
				return err
			}

			life.rendererDrawClosed.Store(true)
			life.phase = 2
		}
		if life.phase == 2 {
			if err := s.partition.release(); err != nil {
				return err
			}
			life.phase = 3
		}
		if life.phase == 3 {
			if err := s.data.release(); err != nil {
				return err
			}
			life.phase = 4
		}
		life.retired = true
		return nil
	})
}
func (d *currentSkinData) release() error {
	if d == nil {
		return nil
	}
	if d.partitionPendingRetain {
		return errors.New("SkinData terminal must finish its exact pending Partition retain")
	}
	return d.current.release(func() error {
		life := d.current
		if life.phase == 0 {
			d.releaseWeightPointers()
			life.phase = 1
		}
		if life.phase == 1 {
			if d.bones != nil {
				d.bones.freed = true
			}
			d.bonesFreed = true
			life.phase = 2
		}
		if life.phase == 2 {
			if err := d.legacyPartition.release(); err != nil {
				return err
			}
			life.phase = 3
		}
		life.retired = true
		return nil
	})
}
func (p *currentSkinPartition) release() error {
	if p == nil {
		return nil
	}
	return p.current.release(func() error {
		life := p.current
		if life.phase == 0 {
			if life.issuer == nil {
				return unsupportedCurrent("Partition terminal has no process renderer observation")
			}
			life.issuer.profileMu.RLock()
			callback := life.issuer.skinPartitionRetirement
			life.issuer.profileMu.RUnlock()
			if callback == nil {
				return unsupportedCurrent("renderer cannot release partition resources")
			}
			if err := callback(CurrentSkinPartitionReference{p}); err != nil {
				return err
			}

			life.rendererDrawClosed.Store(true)
			life.phase = 1
		}
		if life.phase == 1 {

			for j := len(p.blocks) - 1; j >= 0; j-- {
				p.blocks[j].freed = 0x3f
			}
			p.blocksFreed = true
			life.phase = 2
		}
		life.retired = true
		return nil
	})
}

func setCurrentSkinData(slot **currentSkinData, pending *bool, next *currentSkinData) error {
	if *pending {
		if *slot != next {
			return errors.New("Skin Data slot must finish its exact pending retain")
		}
		if err := next.current.retain(); err != nil {
			return err
		}
		*pending = false
		return nil
	}
	if next != nil && (next.current == nil || next.current.terminal || next.current.snapshot) {
		return unsupportedCurrent("Skin Data assignment requires a live physical input")
	}
	if *slot == next {
		return nil
	}
	if err := (*slot).release(); err != nil {
		return err
	}
	*slot = next
	if next != nil {
		*pending = true
		if err := next.current.retain(); err != nil {
			return err
		}
		*pending = false
	}
	return nil
}
func setCurrentSkinPartition(slot **currentSkinPartition, pending *bool, next *currentSkinPartition) error {
	if *pending {
		if *slot != next {
			return errors.New("Skin Partition slot must finish its exact pending retain")
		}
		if err := next.current.retain(); err != nil {
			return err
		}
		*pending = false
		return nil
	}
	if next != nil && (next.current == nil || next.current.terminal || next.current.snapshot) {
		return unsupportedCurrent("Skin Partition assignment requires a live physical input")
	}
	if *slot == next {
		return nil
	}
	if err := (*slot).release(); err != nil {
		return err
	}
	*slot = next
	if next != nil {
		*pending = true
		if err := next.current.retain(); err != nil {
			return err
		}
		*pending = false
	}
	return nil
}

func setCurrentGeometrySkin(node *plotCurrentAV, next *currentSkinState) error {
	if node == nil || node.geometry == nil || node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal {
		return unsupportedCurrent("Skin assignment lacks live physical Geometry")
	}
	if node.skin != nil && node.geometry.skin == nil {
		return unsupportedCurrent("Skin assignment inherited an unowned raw B8")
	}
	member := CurrentSkinSlot{state: node.geometry.skin, pendingRetain: node.geometry.skinPendingRetain}
	err := member.Set(CurrentSkinReference{next})
	node.geometry.skin, node.geometry.skinPendingRetain = member.state, member.pendingRetain
	node.skin = nil
	if member.state != nil {
		node.skin = member.state.identity
	}
	return err
}
func releaseCurrentGeometrySkin(node *plotCurrentAV) error {
	if node.geometry.skinPendingRetain {
		return errors.New("Geometry Skin must finish its pending retain")
	}
	if node.skin != nil && node.geometry.skin == nil {
		return unsupportedCurrent("Geometry terminal inherited an unowned raw Skin")
	}
	return node.geometry.skin.release()
}
