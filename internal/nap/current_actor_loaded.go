// SPDX-License-Identifier: MIT
package nap

const CurrentAnySequence uint16 = 0xffff

type currentLoadedSequenceNode struct {
	next     *currentLoadedSequenceNode
	id       uint16
	sequence *currentActorSequence
}
type currentLoadedSequences struct {
	buckets [37]*currentLoadedSequenceNode
	count   int
}

func (m *currentLoadedSequences) set(sequence *currentActorSequence) {
	bucket := int(sequence.id) % len(m.buckets)
	for n := m.buckets[bucket]; n != nil; n = n.next {
		if n.id == sequence.id {
			n.sequence = sequence
			return
		}
	}
	m.buckets[bucket] = &currentLoadedSequenceNode{next: m.buckets[bucket], id: sequence.id, sequence: sequence}
	m.count++
}
func (m *currentLoadedSequences) remove(id uint16) bool {
	bucket := int(id) % len(m.buckets)
	link := &m.buckets[bucket]
	for *link != nil {
		if (*link).id == id {
			*link = (*link).next
			m.count--
			return true
		}
		link = &(*link).next
	}
	return false
}
func (m *currentLoadedSequences) first() *currentLoadedSequenceNode {
	for _, n := range m.buckets {
		if n != nil {
			return n
		}
	}
	return nil
}
func (m *currentLoadedSequences) next(node *currentLoadedSequenceNode) *currentLoadedSequenceNode {
	if node.next != nil {
		return node.next
	}
	for bucket := int(node.id)%len(m.buckets) + 1; bucket < len(m.buckets); bucket++ {
		if m.buckets[bucket] != nil {
			return m.buckets[bucket]
		}
	}
	return nil
}
func (m *currentLoadedSequences) clone(rebase func(*currentActorSequence) *currentActorSequence) currentLoadedSequences {
	out := currentLoadedSequences{count: m.count}
	for bucket, n := range m.buckets {
		tail := &out.buckets[bucket]
		for ; n != nil; n = n.next {
			*tail = &currentLoadedSequenceNode{id: n.id, sequence: rebase(n.sequence)}
			tail = &(*tail).next
		}
	}
	return out
}
func (a *CurrentActor) loadedSequenceOrder() []uint16 {
	var out []uint16
	for node := a.loaded.first(); node != nil; node = a.loaded.next(node) {
		out = append(out, node.id)
	}
	return out
}

func (a *CurrentActor) visitRegistrationSequences(registration *currentEventRegistration, visit func(uint16) error) error {
	if registration.Sequence != CurrentAnySequence {
		return visit(registration.Sequence)
	}
	for node := a.loaded.first(); node != nil; {
		id := node.id
		node = a.loaded.next(node)
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
