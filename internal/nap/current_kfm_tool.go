// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentKFMTool struct {
	issuer                                *EffectIssuer
	life                                  currentAnimationLifetime
	definition                            *KFMManager
	basePath, resourcePath, model, master currentKFMString
	actions                               currentKFMMap[currentKFMAction]
	groups                                currentKFMMap[currentKFMGroup]
	defaults                              [2]*currentKFMTransition
	loaded                                bool
	load                                  *currentKFMBinaryFrame
	resourceQuery                         *currentKFMResourceQuery
	actionCursor                          *currentKFMMapEntry[currentKFMAction]
	actionPending                         *currentKFMAction
	groupCursor                           *currentKFMMapEntry[currentKFMGroup]
	groupPending                          *currentKFMGroup
}

type currentKFMString struct {
	name               currentNameOwner
	interned, snapshot bool
	value              string
	present, released  bool
	buffer             *currentKFMResourceBuffer
}

func (s *currentKFMString) release() error {
	if s == nil {
		return nil
	}
	if s.interned {
		if s.snapshot {
			return unsupportedCurrent("KFM observation cannot release a physical name")
		}
		if _, _, err := s.name.physicalValue(s.present); err != nil {
			return err
		}
		if err := s.name.release(); err != nil {
			return err
		}
		s.released = s.present
		return nil
	}
	if !s.present {
		return nil
	}
	if s.released || s.buffer != nil && s.buffer.released {
		return unsupportedCurrent("KFM string owner was already released")
	}
	if s.buffer != nil {
		s.buffer.released = true
	}
	s.released = true
	return nil
}

type currentKFMAction struct {
	id, root          uint16
	file              currentKFMString
	transitions       currentKFMMap[currentKFMTransition]
	wireIndex         int
	terminal, retired bool
	phase             uint8
	cursor            *currentKFMMapEntry[currentKFMTransition]
	pending           *currentKFMTransition
}
type currentKFMTransition struct {
	kind, durationBits, tag     uint32
	pairs                       []*currentKFMTextPair
	pairsCount, pairsCapacity   uint32
	chains                      []currentKFMChain
	chainsCount, chainsCapacity uint32
	pairsFreed, chainsFreed     bool
	terminal, retired           bool
	phase                       uint8
	pairDelete                  uint32
}
type currentKFMTextPair struct {
	first, second currentKFMString
	phase         uint8
	retired       bool
}
type currentKFMChain struct {
	sequence  uint16
	valueBits uint32
}
type currentKFMGroup struct {
	name              currentKFMString
	terminal, retired bool
}

func newCurrentKFMTool(issuer *EffectIssuer) *currentKFMTool {
	p := &currentKFMTool{issuer: issuer, life: currentAnimationLifetime{kind: "NiKFMTool"}}
	p.model, p.master = newCurrentKFMName(issuer), newCurrentKFMName(issuer)
	p.actions.construct()
	p.groups.construct()

	p.defaults[0] = &currentKFMTransition{kind: 1, durationBits: 0x3e800000, tag: 4}
	p.defaults[1] = &currentKFMTransition{kind: 2, durationBits: 0x3e800000, tag: 5}
	return p
}
func (p *currentKFMTool) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}
func (p *currentKFMTool) release() error {
	if p == nil {
		return nil
	}
	if p.resourceQuery != nil && p.life.references == 1 {
		return unsupportedCurrent("KFM last release cannot discard its pending resource query")
	}
	return p.life.release(p.destroy)
}
func (p *currentKFMTool) destroy() error {
	if p.resourceQuery != nil {
		return unsupportedCurrent("KFM terminal cannot discard its pending resource query")
	}

	if p.life.phase == 0 {
		if err := p.basePath.release(); err != nil {
			return err
		}
		p.life.phase = 1
	}
	if p.life.phase == 1 {
		if err := p.resourcePath.release(); err != nil {
			return err
		}
		p.life.phase = 2
	}
	if p.life.phase == 2 {
		if err := p.model.release(); err != nil {
			return err
		}
		p.life.phase = 3
	}
	if p.life.phase == 3 {
		if err := p.master.release(); err != nil {
			return err
		}
		p.actionCursor = p.actions.first()
		p.life.phase = 4
	}
	if p.life.phase == 4 {
		for p.actionCursor != nil || p.actionPending != nil {
			if p.actionPending == nil {
				n := p.actionCursor
				p.actionCursor = p.actions.next(n)
				p.actionPending = n.value
			}
			if p.actionPending != nil {
				if err := p.actionPending.destroy(); err != nil {
					return err
				}
				p.actionPending = nil
			}
		}
		p.groupCursor = p.groups.first()
		p.life.phase = 5
	}
	if p.life.phase == 5 {
		for p.groupCursor != nil || p.groupPending != nil {
			if p.groupPending == nil {
				n := p.groupCursor
				p.groupCursor = p.groups.next(n)
				p.groupPending = n.value
			}
			if p.groupPending != nil {

				return unsupportedCurrent("KFM terminal requires its populated group payload receiver")
			}
		}
		p.life.phase = 6
	}
	for p.life.phase == 6 || p.life.phase == 7 {
		q := p.defaults[p.life.phase-6]
		if q != nil {
			if err := q.destroy(); err != nil {
				return err
			}
		}
		p.life.phase++
	}
	if p.life.phase == 8 {
		if err := p.groups.destroyIndex(); err != nil {
			return err
		}
		p.life.phase = 9
	}
	if p.life.phase == 9 {
		if err := p.actions.destroyIndex(); err != nil {
			return err
		}
		p.life.phase = 10
	}
	p.life.retired = true
	return nil
}
func (a *currentKFMAction) destroy() error {
	if a.retired {
		return unsupportedCurrent("KFM raw action was already freed")
	}
	a.terminal = true
	if a.phase == 0 {
		if err := a.file.release(); err != nil {
			return err
		}
		a.cursor = a.transitions.first()
		a.phase = 1
	}
	if a.phase == 1 {
		for a.cursor != nil || a.pending != nil {
			if a.pending == nil {
				n := a.cursor
				a.cursor = a.transitions.next(n)
				a.pending = n.value
			}
			if q := a.pending; q != nil {
				effective := q.tag
				if effective == 6 {
					effective = q.kind
				}
				if effective != 4 && effective != 5 {
					if err := q.destroy(); err != nil {
						return err
					}
				}
				a.pending = nil
			}
		}
		a.phase = 2
	}
	if a.phase == 2 {
		if err := a.transitions.destroyIndex(); err != nil {
			return err
		}
		a.phase = 3
	}
	a.retired = true
	return nil
}
func (q *currentKFMTransition) destroy() error {
	if q.retired {
		return unsupportedCurrent("KFM raw transition was already freed")
	}
	q.terminal = true
	if q.phase == 0 {
		for q.pairDelete < q.pairsCount {
			pair := q.pairs[q.pairDelete]
			if pair != nil {
				if pair.phase == 0 {
					if err := pair.first.release(); err != nil {
						return err
					}
					pair.phase = 1
				}
				if pair.phase == 1 {
					if err := pair.second.release(); err != nil {
						return err
					}
					pair.phase = 2
				}
				pair.retired = true
			}
			q.pairDelete++
		}
		q.pairsCount = 0
		q.phase = 1
	}
	if q.phase == 1 {
		q.chainsFreed = q.chainsCapacity != 0
		q.phase = 2
	}
	if q.phase == 2 {
		q.pairsFreed = q.pairsCapacity != 0
		q.phase = 3
	}
	q.retired = true
	return nil
}

func (p *currentKFMTool) setBasePath(path string, present bool) error {
	if p == nil || p.life.snapshot || p.life.terminal || p.resourceQuery != nil {
		return unsupportedCurrent("KFM base-path receiver is not a live physical Tool without a pending query")
	}
	if err := p.basePath.release(); err != nil {
		return err
	}
	p.basePath = currentKFMString{}
	if present {
		p.basePath = currentKFMString{value: sourceCString(path), present: true}
	}
	return nil
}
func (p *currentKFMTool) readable() error {
	if p == nil || p.life.terminal || !p.loaded {
		return unsupportedCurrent("KFM observation requires a completed live Tool")
	}
	return nil
}
func (p *currentKFMTool) masterName() (string, bool, error) {
	if err := p.readable(); err != nil {
		return "", false, err
	}
	if p.master.released {
		return "", false, unsupportedCurrent("KFM master owner was released")
	}
	return p.master.value, p.master.present, nil
}

type CurrentKFMReference struct{ tool *currentKFMTool }

func (r CurrentKFMReference) IsNull() bool   { return r.tool == nil }
func (r CurrentKFMReference) Retain() error  { return r.tool.retain() }
func (r CurrentKFMReference) Release() error { return r.tool.release() }
func (r CurrentKFMReference) ReferenceCount() (uint32, error) {
	if r.tool == nil {
		return 0, nil
	}
	if r.tool.life.snapshot {
		return 0, unsupportedCurrent("KFM snapshot has no native count")
	}
	return r.tool.life.references, nil
}

func (r CurrentKFMReference) ActionIDs() ([]uint16, error) {
	keys, err := r.ActionIDs32()
	if err != nil {
		return nil, err
	}
	var ids []uint16
	for _, key := range keys {
		ids = append(ids, uint16(key))
	}
	return ids, nil
}

func (r CurrentKFMReference) ActionIDs32() ([]uint32, error) {
	if err := r.tool.readable(); err != nil {
		return nil, err
	}
	var ids []uint32
	for entry := r.tool.actions.first(); entry != nil; entry = r.tool.actions.next(entry) {
		ids = append(ids, entry.key)
	}
	return ids, nil
}

func (r CurrentKFMReference) Definition() (*KFMManager, error) {
	if err := r.tool.readable(); err != nil {
		return nil, err
	}
	return r.tool.definition, nil
}
func (r CurrentKFMReference) MasterName() (string, bool, error) { return r.tool.masterName() }
func (r CurrentKFMReference) BasePath() (string, bool, error) {
	if err := r.tool.readable(); err != nil {
		return "", false, err
	}
	if r.tool.basePath.released {
		return "", false, unsupportedCurrent("KFM base-path owner was released")
	}
	return r.tool.basePath.value, r.tool.basePath.present, nil
}
func (r CurrentKFMReference) SetBasePath(path string, present bool) error {
	return r.tool.setBasePath(path, present)
}
func (r CurrentKFMReference) Action(id uint16) (KFMSequence, bool, error) {
	a, err := r.lookupAction(uint32(id))
	if err != nil || a == nil {
		return KFMSequence{}, false, err
	}
	out := r.tool.definition.Sequences[a.wireIndex]
	out.ID, out.Root, out.File = uint32(a.id), uint32(a.root), a.file.value
	return out, true, nil
}

func (r CurrentKFMReference) ActionSourceIndex32(key uint32) (int, bool, error) {
	a, err := r.lookupAction(key)
	if err != nil || a == nil {
		return -1, false, err
	}
	return a.wireIndex, true, nil
}

func (r CurrentKFMReference) lookupAction(key uint32) (*currentKFMAction, error) {
	if err := r.tool.readable(); err != nil {
		return nil, err
	}
	n := r.tool.actions.get(key)
	if n == nil || n.value == nil {
		return nil, nil
	}
	a := n.value
	if a.terminal || a.file.released {
		return nil, unsupportedCurrent("KFM action is not live")
	}
	if a.wireIndex < 0 || a.wireIndex >= len(r.tool.definition.Sequences) {
		return nil, errors.New("KFM action lost its authored provenance")
	}
	return a, nil
}

func (r CurrentKFMReference) Transition(from, to uint16) (KFMTransition, bool, error) {
	if err := r.tool.readable(); err != nil {
		return KFMTransition{}, false, err
	}
	n := r.tool.actions.get(uint32(from))
	if n == nil || n.value == nil {
		return KFMTransition{}, false, nil
	}
	item := n.value.transitions.get(uint32(to))
	if item == nil || item.value == nil {
		return KFMTransition{}, false, nil
	}
	q := item.value
	if q.terminal {
		return KFMTransition{}, false, unsupportedCurrent("KFM transition is not live")
	}
	out := KFMTransition{Target: uint32(to), Kind: q.kind, ValueBits: q.durationBits}
	for j := uint32(0); j < q.pairsCount; j++ {
		pair := q.pairs[j]
		if pair == nil || pair.retired || pair.first.released || pair.second.released {
			return KFMTransition{}, false, unsupportedCurrent("KFM transition text pair has no live payload")
		}
		out.TextPairs = append(out.TextPairs, [2]string{pair.first.value, pair.second.value})
	}
	for j := uint32(0); j < q.chainsCount; j++ {
		x := q.chains[j]
		out.Records = append(out.Records, [2]uint32{uint32(x.sequence), x.valueBits})
	}
	return out, true, nil
}

type CurrentKFMSlot struct {
	value         *currentKFMTool
	pendingRetain bool
}

func (s *CurrentKFMSlot) Borrow() CurrentKFMReference {
	if s == nil {
		return CurrentKFMReference{}
	}
	return CurrentKFMReference{tool: s.value}
}
func (s *CurrentKFMSlot) Set(r CurrentKFMReference) error {
	if s == nil {
		return errors.New("nil KFM owner slot")
	}
	if s.pendingRetain {
		if err := s.value.retain(); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	if s.value == r.tool {
		return nil
	}
	if err := s.value.release(); err != nil {
		return err
	}
	s.value = r.tool
	if r.tool != nil {
		s.pendingRetain = true
		if err := r.tool.retain(); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}
func (s *CurrentKFMSlot) Clear() error { return s.Set(CurrentKFMReference{}) }
func (s *CurrentKFMSlot) releaseMember() error {
	if s == nil {
		return nil
	}
	if s.pendingRetain {
		if err := s.value.retain(); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return s.value.release()
}

type currentKFMMapEntry[T any] struct {
	next    *currentKFMMapEntry[T]
	key     uint32
	value   *T
	retired bool
}
type currentKFMMap[T any] struct {
	buckets            [37]*currentKFMMapEntry[T]
	count              uint32
	constructed, freed bool
}

func (m *currentKFMMap[T]) construct() { m.constructed = true }
func (m *currentKFMMap[T]) get(key uint32) *currentKFMMapEntry[T] {
	for n := m.buckets[key%uint32(len(m.buckets))]; n != nil; n = n.next {
		if n.key == key {
			return n
		}
	}
	return nil
}
func (m *currentKFMMap[T]) insert(key uint32, value *T) error {
	if !m.constructed || m.freed {
		return unsupportedCurrent("KFM hash has no live bucket storage")
	}
	if old := m.get(key); old != nil {
		if old.value == value {
			return nil
		}

		return unsupportedCurrent("KFM raw hash replacement key %d requires its retained old-payload prefix", key)
	}
	at := key % uint32(len(m.buckets))
	m.buckets[at] = &currentKFMMapEntry[T]{next: m.buckets[at], key: key, value: value}
	m.count++
	return nil
}
func (m *currentKFMMap[T]) first() *currentKFMMapEntry[T] {
	for _, n := range m.buckets {
		if n != nil {
			return n
		}
	}
	return nil
}
func (m *currentKFMMap[T]) next(n *currentKFMMapEntry[T]) *currentKFMMapEntry[T] {
	if n == nil {
		return nil
	}
	if n.next != nil {
		return n.next
	}
	for j := n.key%uint32(len(m.buckets)) + 1; j < uint32(len(m.buckets)); j++ {
		if m.buckets[j] != nil {
			return m.buckets[j]
		}
	}
	return nil
}
func (m *currentKFMMap[T]) destroyIndex() error {
	if !m.constructed || m.freed {
		return fmt.Errorf("KFM hash index has no live storage")
	}
	for at, n := range m.buckets {
		for ; n != nil; n = n.next {
			n.retired = true
		}
		m.buckets[at] = nil
	}
	m.count = 0
	m.freed = true
	return nil
}

func newCurrentKFMName(p *EffectIssuer) currentKFMString {
	return currentKFMString{interned: true, name: currentNameOwner{manager: p.currentNames()}}
}
func (s *currentKFMString) loadInterned(m *currentNameManager, value string, present bool) error {
	if s == nil || !s.interned || s.snapshot {
		return unsupportedCurrent("KFM name Load requires its live interned location")
	}
	if err := m.load(&s.name, currentNameLiteral(value, present)); err != nil {
		return err
	}
	return s.observeInterned()
}
func (s *currentKFMString) replaceInterned(input currentNameInput) error {
	if s == nil || !s.interned || s.snapshot {
		return unsupportedCurrent("KFM name setter requires its live interned location")
	}
	if _, _, err := s.name.physicalValue(s.present); err != nil {
		return err
	}
	if err := s.name.manager.replace(&s.name, input); err != nil {
		s.released = s.name.released
		return err
	}
	return s.observeInterned()
}
func (s *currentKFMString) observeInterned() error {
	value, present, err := s.name.value()
	if err != nil {
		return err
	}
	s.value, s.present, s.released = value, present, false
	return nil
}
