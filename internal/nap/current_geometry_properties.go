// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type currentPropertyPointerSlot struct {
	ref           currentUnitPropertyRef
	pendingRetain bool
}

func (s *currentPropertyPointerSlot) finishRetain() error {
	if s.pendingRetain {
		if err := retainCurrentProperty(s.ref.physicalProperty()); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}

func (s *currentPropertyPointerSlot) set(ref currentUnitPropertyRef) error {
	if err := s.finishRetain(); err != nil {
		return err
	}
	old, next := s.ref.physicalProperty(), ref.physicalProperty()
	if next == nil && (ref.origin != nil || ref.generated != nil || ref.observation != nil) {
		return unsupportedCurrent("PropertyState slot requires its actual property table pointer")
	}
	if old == next {
		if old != nil && old.terminal {
			return unsupportedCurrent("PropertyState slot is pending %s retirement", old.kind)
		}
		return nil
	}
	if old != nil {
		if err := releaseCurrentProperty(old); err != nil {
			return err
		}
	}
	s.ref = ref
	if next != nil {
		s.pendingRetain = true
		return s.finishRetain()
	}
	return nil
}

func (s *currentPropertyPointerSlot) release() error {
	if err := s.finishRetain(); err != nil {
		return err
	}
	if p := s.ref.physicalProperty(); p != nil {
		return releaseCurrentProperty(p)
	}
	if s.ref.origin != nil || s.ref.generated != nil || s.ref.observation != nil {
		return unsupportedCurrent("PropertyState destructor reached an unknown property owner")
	}
	return nil
}

type currentPropertyState struct {
	references        uint32
	slots             [currentPropertySlotCount]currentPropertyPointerSlot
	terminal, retired bool
	releaseIndex      int
	view              *currentReachedProperties
}

func retainCurrentPropertyState(p *currentPropertyState) error {
	if p == nil || p.terminal || p.retired || p.references == math.MaxUint32 {
		return unsupportedCurrent("CURRENT PropertyState has no retainable physical header")
	}
	p.references++
	return nil
}

func releaseCurrentPropertyState(p *currentPropertyState) error {
	if p == nil {
		return errors.New("CURRENT PropertyState release has no pointer")
	}
	if p.retired {
		return nil
	}
	if !p.terminal {
		if p.references == 0 {
			return errors.New("CURRENT PropertyState has no releasable strong reference")
		}
		p.references--
		if p.references != 0 {
			return nil
		}
		p.terminal, p.releaseIndex = true, currentPropertySlotCount-1
	}
	return p.destroy()
}

func (p *currentPropertyState) destroy() error {
	for p.releaseIndex >= 0 {
		if err := p.slots[p.releaseIndex].release(); err != nil {
			return err
		}
		p.releaseIndex--
	}
	p.retired = true
	return nil
}

type currentPropertyStateSlot struct {
	value                   *currentPropertyState
	pendingRetain, released bool
}

func (s *currentPropertyStateSlot) finishRetain() error {
	if s.pendingRetain {
		if err := retainCurrentPropertyState(s.value); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}

func (s *currentPropertyStateSlot) set(value *currentPropertyState) error {
	if s == nil || s.released {
		return unsupportedCurrent("CURRENT PropertyState slot is absent or already destroyed")
	}
	if err := s.finishRetain(); err != nil {
		return err
	}
	if s.value == value {
		if value != nil && value.terminal {
			return unsupportedCurrent("CURRENT PropertyState slot is pending terminal release")
		}
		return nil
	}
	if s.value != nil {
		if err := releaseCurrentPropertyState(s.value); err != nil {
			return err
		}
	}
	s.value = value
	if value != nil {
		s.pendingRetain = true
		return s.finishRetain()
	}
	return nil
}

func (s *currentPropertyStateSlot) release() error {
	if s == nil || s.released {
		return nil
	}
	if err := s.finishRetain(); err != nil {
		return err
	}
	if s.value != nil {
		if err := releaseCurrentPropertyState(s.value); err != nil {
			return err
		}
	}
	s.released = true
	return nil
}

func initializeCurrentGeometryProperties(node *plotCurrentAV) {
	node.geometryProperties = new(currentPropertyStateSlot)
}

func releaseCurrentGeometryProperties(node *plotCurrentAV) error {
	if node == nil || node.geometryProperties == nil || node.effectSnapshot {
		return unsupportedCurrent("Geometry AC release lacks its literal constructor")
	}
	return node.geometryProperties.release()
}

type currentPropertyCleanupEntry struct {
	slot *currentPropertyStateSlot
	raw  *currentPropertyState
}

type currentPropertyPreparation struct {
	entries []currentPropertyCleanupEntry
	pending error
}

type CurrentPropertyCleanupError struct {
	cause error
	op    *currentPropertyPreparation
}

func (e *CurrentPropertyCleanupError) Error() string {
	return fmt.Sprintf("CURRENT Properties cleanup pending: %v (cause: %v)", e.op.pending, e.cause)
}
func (e *CurrentPropertyCleanupError) Unwrap() error { return e.cause }

func (e *CurrentPropertyCleanupError) FinishCleanup() error {
	if e == nil || e.op == nil {
		return nil
	}
	e.op.pending = nil
	return e.op.finish()
}

func (op *currentPropertyPreparation) local() *currentPropertyStateSlot {
	slot := new(currentPropertyStateSlot)
	op.entries = append(op.entries, currentPropertyCleanupEntry{slot: slot})
	return slot
}

func (op *currentPropertyPreparation) release(slot *currentPropertyStateSlot) error {
	if err := slot.release(); err != nil {
		op.pending = err
		return err
	}
	return nil
}

func (op *currentPropertyPreparation) construct(slot *currentPropertyStateSlot,
	source *[currentPropertySlotCount]currentPropertyPointerSlot) error {
	value := &currentPropertyState{}
	entry := len(op.entries)
	op.entries = append(op.entries, currentPropertyCleanupEntry{raw: value})
	if source == nil {

		op.pending = unsupportedCurrent("property copy received null state")
		return op.pending
	}
	for n := range value.slots {
		if err := value.slots[n].set(source[n].ref); err != nil {
			return err
		}
	}
	err := slot.set(value)
	if slot.value == value {
		op.entries[entry].raw = nil
	}
	return err
}

func (op *currentPropertyPreparation) finish() error {
	for n := len(op.entries) - 1; n >= 0; n-- {
		entry := &op.entries[n]
		if entry.slot != nil {
			if err := op.release(entry.slot); err != nil {
				return err
			}
		}
		if value := entry.raw; value != nil {

			if !value.terminal {
				if value.references != 0 {
					op.pending = errors.New("Properties raw allocation acquired an unrecorded owner")
					return op.pending
				}
				value.terminal, value.releaseIndex = true, currentPropertySlotCount-1
			}
			if err := value.destroy(); err != nil {
				op.pending = err
				return err
			}
			entry.raw = nil
		}
	}
	return nil
}

func (op *currentPropertyPreparation) finishReturn(cause error) error {

	if op.pending == nil {
		if cleanup := op.finish(); cleanup != nil && cause == nil {
			cause = cleanup
		}
	}
	if op.pending != nil {
		return &CurrentPropertyCleanupError{cause: cause, op: op}
	}
	return cause
}

func (op *currentPropertyPreparation) merge(node *plotCurrentAV, incoming *currentPropertyState,
	copyState bool, output *currentPropertyStateSlot) error {
	if node == nil || node.effectSnapshot || node.unitProperties == nil ||
		!node.unitProperties.physical || node.unitProperties.retired {
		return unsupportedCurrent("Properties visit requires the physical AV property list")
	}
	if node.unitProperties.mutation != nil || node.unitProperties.copyPending != nil || node.unitProperties.shadowPending != nil {
		return unsupportedCurrent("Properties visit must finish the existing list operation first")
	}
	if incoming != nil && incoming.terminal {
		return unsupportedCurrent("Properties visit requires its live incoming state")
	}
	if len(node.unitProperties.local) == 0 {
		return output.set(incoming)
	}
	local := op.local()
	if copyState {
		var source *[currentPropertySlotCount]currentPropertyPointerSlot
		if incoming != nil {
			source = &incoming.slots
		}
		if err := op.construct(local, source); err != nil {
			return err
		}
	} else {

		if incoming == nil {
			return unsupportedCurrent("in-place property merge has no destination state")
		}
		if err := local.set(incoming); err != nil {
			return err
		}
	}
	for _, ref := range node.unitProperties.local {
		property := ref.physicalProperty()
		if property == nil {
			if !ref.present() {
				continue
			}
			return unsupportedCurrent("Properties visit reached an unqualified property table pointer")
		}
		slot, err := currentPropertyType(property.kind)
		if err != nil {
			return err
		}
		if err := local.value.slots[slot].set(ref); err != nil {
			return err
		}
	}
	if err := output.set(local.value); err != nil {
		return err
	}
	return op.release(local)
}

func (node *plotCurrentAV) projectCurrentPropertyState(value *currentPropertyState) {
	if value == nil {

		node.unitProperties.surface = nil
		node.unitProperties.prepared, node.unitProperties.fogObserved = false, false
		return
	}

	view := currentReachedProperties{
		unitMaterial: value.slots[3].ref, unitTexturing: value.slots[8].ref,
		unitAlpha: value.slots[0].ref, unitSpecular: value.slots[6].ref,
		unitDepth: value.slots[11].ref, unitStencil: value.slots[7].ref,
		unitVertex: value.slots[9].ref, unitShade: value.slots[5].ref,
		unitFog: value.slots[2].ref,
	}
	value.view = view.share(value.view, node.unitProperties.surface)
	node.unitProperties.surface = value.view
	node.unitProperties.prepared = true
	node.unitProperties.fogObserved = true
}

func (s *CurrentTree) visitCurrentProperties(root int, incoming *currentPropertyState, op *currentPropertyPreparation, direct bool) error {

	active := make(map[*plotCurrentAV]bool)
	var visit func(*CurrentTree, int, *currentPropertyState) error
	visit = func(tree *CurrentTree, id int, incoming *currentPropertyState) (result error) {
		if !tree.valid(id) {
			return errors.New("Properties child graph is missing or cyclic")
		}
		node := tree.nodes[id]
		if active[node] {
			return errors.New("Properties child graph is missing or cyclic")
		}
		active[node] = true
		defer delete(active, node)
		mesh := node.record != nil && node.record.Type == "NiParticleMeshes"
		if mesh {

			defer func() {
				if result != nil && op.pending == nil {
					op.pending = result
				}
			}()
			life, err := currentAVLifetimeOf(node)
			if err != nil {
				return err
			}
			if life.terminal {
				return unsupportedCurrent("Mesh Properties reached a terminal AV")
			}
		} else if direct {
			if err := currentExplicitStateReceiver(node); err != nil {
				return err
			}
		}
		if node.record == nil || node.effectSnapshot || node.effectLifetime == nil {
			return unsupportedCurrent("Properties virtual call has no physical AV receiver")
		}
		if node.unitProperties != nil && (node.unitProperties.copyPending != nil || node.unitProperties.shadowPending != nil) {
			return unsupportedCurrent("Properties visit must finish the pending outer list call")
		}
		if node.record.Type == "NiCamera" && node.camera != nil {
			return nil
		}
		if _, effect := dynamicEffectKind(node.record.Type); effect {
			return nil
		}
		if tree.IsNode(id) {
			local := op.local()
			if err := op.merge(node, incoming, true, local); err != nil {
				return err
			}
			node.projectCurrentPropertyState(local.value)

			if err := tree.visitCurrentExplicitStateChildren(node, func(child int) error {
				return visit(tree, child, local.value)
			}); err != nil {
				return err
			}
			return op.release(local)
		}
		if node.geometry != nil {
			temporary := op.local()
			if err := op.merge(node, incoming, true, temporary); err != nil {
				return err
			}
			if node.geometryProperties == nil {
				return unsupportedCurrent("Geometry Properties has unknown incoming AC storage")
			}
			if err := node.geometryProperties.set(temporary.value); err != nil {
				return err
			}
			node.projectCurrentPropertyState(node.geometryProperties.value)
			if err := op.release(temporary); err != nil {
				return err
			}
			if mesh {

				ref, err := node.legacyMeshStateReceiver()
				if err != nil {
					return err
				}
				state := node.geometryProperties.value
				receiverTree, receiver, err := ref.Resolve()
				if err != nil {
					return err
				}
				return visit(receiverTree, receiver, state)
			}
			return nil
		}
		return unsupportedCurrent("Properties virtual receiver %s is not qualified", node.record.Type)
	}

	return visit(s, root, incoming)
}

func (s *CurrentTree) prepareCurrentProperties(root int) (err error) {
	if s != nil && s.shadowMaterialPending != nil {
		return unsupportedCurrent("CURRENT Properties must finish the pending Unit shadow material call")
	}
	if s == nil || !s.valid(root) || s.effects == nil {
		return unsupportedCurrent("CURRENT Properties requires a real root and process issuer")
	}
	if node := s.nodes[root]; node.effectSnapshot || node.effectLifetime == nil {

		originRoot, sourcePath := -1, ""
		var originTree, namespace *CurrentTree
		if node.origin != nil {
			originRoot, originTree = node.origin.root, node.origin.tree
			sourcePath = node.origin.SourceModelPath()
		}
		recordType, recordName := "", ""
		if node.record != nil {
			recordType, recordName = node.record.Type, node.record.Name
		}
		phase, references, terminal, retired := "", uint32(0), false, false
		if life := node.effectLifetime; life != nil {
			phase, references, terminal, retired, namespace = life.phase, life.references, life.terminal, life.retired, life.namespace
		}
		return unsupportedCurrent("CURRENT Properties cannot construct from a publication or legacy AV (root=%d snapshot=%t lifetime_missing=%t tree=%p av=%p origin=%p origin_root=%d origin_tree=%p source=%q record=%d occurrence=%d parent=%d type=%q name=%q child_storage_known=%t lifetime_phase=%q references=%d terminal=%t retired=%t namespace=%p)",
			root, node.effectSnapshot, node.effectLifetime == nil, s, node, node.origin, originRoot, originTree, sourcePath,
			node.source, node.occurrence, node.parent, recordType, recordName, node.childStorageKnown, phase, references, terminal, retired, namespace)
	}
	issuer := s.effects
	if issuer.defaultPropertiesIssue != nil {
		return issuer.defaultPropertiesIssue
	}
	if !issuer.defaultPropertiesReady {
		return unsupportedCurrent("CURRENT process property initializers have not run")
	}
	op := new(currentPropertyPreparation)
	defer func() { err = op.finishReturn(err) }()

	parents := make(map[int]bool)
	var aggregate func(int, *currentPropertyStateSlot) error
	aggregate = func(id int, output *currentPropertyStateSlot) error {
		if !s.valid(id) || parents[id] {
			return errors.New("Properties ancestor chain is missing or cyclic")
		}
		parents[id] = true
		defer delete(parents, id)
		node, local := s.nodes[id], op.local()
		if node.parent < 0 {
			if err := op.construct(local, &issuer.defaultProperties); err != nil {
				return err
			}
		} else {
			temporary := op.local()
			if err := aggregate(node.parent, temporary); err != nil {
				return err
			}
			if err := local.set(temporary.value); err != nil {
				return err
			}
			if err := op.release(temporary); err != nil {
				return err
			}
		}
		if err := op.merge(node, local.value, false, output); err != nil {
			return err
		}
		return op.release(local)
	}

	local := op.local()
	if parent := s.nodes[root].parent; parent >= 0 {
		temporary := op.local()
		if err := aggregate(parent, temporary); err != nil {
			return err
		}
		if err := local.set(temporary.value); err != nil {
			return err
		}
		if err := op.release(temporary); err != nil {
			return err
		}
	} else if err := op.construct(local, &issuer.defaultProperties); err != nil {
		return err
	}
	if err := s.visitCurrentProperties(root, local.value, op, false); err != nil {
		return err
	}
	return op.release(local)
}
