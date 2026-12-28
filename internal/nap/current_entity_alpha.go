// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type CurrentEntityAlphaState struct {
	alpha              CurrentPropertyReference
	materials          []CurrentPropertyReference
	materialsAllocated bool
	pending            *currentEntityAlphaCall
	retiring, retired  bool
}

type currentEntityAlphaCall struct {
	owner      *CurrentEntityAlphaState
	tree       *CurrentTree
	root       int
	flags      *uint32
	value      float32
	initialize bool
	phase      uint8
	material   int
	walk       *currentEntityAlphaWalk
	innerState *currentUnitProperties
	inner      *currentPropertyListMutation
	innerNext  uint8
	properties *CurrentPropertyCleanupError
	refusal    error
	done       bool
}

type CurrentEntityAlphaCleanupError struct {
	cause     error
	latest    error
	operation *currentEntityAlphaCall
}

func (e *CurrentEntityAlphaCleanupError) Error() string {
	if e == nil {
		return "CURRENT entity alpha cleanup pending"
	}
	return fmt.Sprintf("CURRENT entity alpha cleanup pending: %v", e.Unwrap())
}
func (e *CurrentEntityAlphaCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.latest == nil {
		return e.cause
	}
	return errors.Join(e.latest, e.cause)
}
func (e *CurrentEntityAlphaCleanupError) CleanupComplete() bool {
	return e != nil && e.operation != nil && e.operation.done
}
func (e *CurrentEntityAlphaCleanupError) FinishCleanup() error {
	if e == nil || e.operation == nil || e.operation.done {
		return nil
	}
	if err := e.operation.finish(); err != nil {
		return &CurrentEntityAlphaCleanupError{cause: e.cause, latest: err, operation: e.operation}
	}
	return nil
}

func (s *CurrentTree) SetCurrentEntityAlpha(root int, state *CurrentEntityAlphaState, flags *uint32, entityAlpha *float32, value float32) error {
	if root < 0 {
		return nil
	}
	if s == nil || state == nil || flags == nil || entityAlpha == nil || !s.valid(root) {
		return errors.New("entity alpha lacks its actual Entity/CURRENT fields")
	}
	if state.retiring || state.retired || state.pending != nil {
		return unsupportedCurrent("entity alpha must finish its exact pending call or retain its live owner")
	}
	ref, err := s.AVReference(root)
	if err != nil {
		return err
	}
	if ref.node.effectLifetime == nil || ref.node.effectLifetime.terminal {
		return unsupportedCurrent("entity alpha requires a live physical root")
	}

	op := &currentEntityAlphaCall{owner: state, tree: s, root: root, flags: flags,
		value: value, initialize: *flags&0x10 == 0}
	state.pending = op
	*entityAlpha = value
	if err := op.finish(); err != nil {
		return &CurrentEntityAlphaCleanupError{cause: err, operation: op}
	}
	return nil
}

func (s *CurrentEntityAlphaState) RetireBuffers() error {
	if s == nil || s.retired {
		return nil
	}
	s.retiring = true
	if op := s.pending; op != nil {
		if op.owner != s || op.done {
			return unsupportedCurrent("entity alpha terminal lost its exact call frame")
		}
		if err := op.finishInner(false); err != nil {
			return &CurrentEntityAlphaCleanupError{cause: err, operation: op}
		}
		if op.properties != nil {
			if err := op.properties.FinishCleanup(); err != nil {
				return &CurrentEntityAlphaCleanupError{cause: err, operation: op}
			}
			op.properties = nil
		}

		if err := deleteUnownedGeneratedProperty(s.alpha); err != nil {
			return err
		}
		op.close()
	}
	s.materials = nil
	s.materialsAllocated = false
	s.retired = true
	return nil
}

func (op *currentEntityAlphaCall) close() {
	op.done = true
	if op.owner != nil && op.owner.pending == op {
		op.owner.pending = nil
	}
	op.tree, op.flags, op.walk = nil, nil, nil
	op.innerState, op.inner, op.properties = nil, nil, nil
}
func (op *currentEntityAlphaCall) fail(err error) error {
	op.refusal = err
	return err
}
func (op *currentEntityAlphaCall) rememberInner(err error, next uint8) error {
	var inner *CurrentPropertyListCleanupError
	if !errors.As(err, &inner) || inner.state == nil || inner.operation == nil {
		return op.fail(err)
	}
	op.innerState, op.inner, op.innerNext = inner.state, inner.operation, next
	return err
}
func (op *currentEntityAlphaCall) finishInner(resume bool) error {
	if op.inner == nil {
		return nil
	}
	if !op.inner.done {
		if op.innerState == nil || op.innerState.mutation != op.inner {
			return unsupportedCurrent("entity alpha lost its actual property temporary")
		}
		if err := op.innerState.finishPropertyMutation(); err != nil {
			return &CurrentPropertyListCleanupError{cause: err, state: op.innerState, operation: op.inner}
		}
	} else if op.innerState == nil || op.innerState.mutation != nil {
		return unsupportedCurrent("entity alpha cleanup overlapped another property mutation")
	}
	refusal := op.inner.scanRefusal
	op.innerState, op.inner = nil, nil
	if !resume {
		return nil
	}
	if refusal != nil {
		return op.fail(refusal)
	}
	op.phase = op.innerNext
	return nil
}

func (op *currentEntityAlphaCall) finish() error {
	if op == nil || op.done {
		return nil
	}
	if op.owner == nil || op.owner.pending != op || op.tree == nil || op.flags == nil {
		return unsupportedCurrent("entity alpha lost its physical caller continuation")
	}
	if op.owner.retiring {
		return op.owner.RetireBuffers()
	}
	if err := op.finishInner(true); err != nil {
		return err
	}
	if op.refusal != nil {

		if op.properties != nil {
			if err := op.properties.FinishCleanup(); err != nil {
				return err
			}
			op.properties = nil
		}
		return op.refusal
	}
	state := op.owner
	for {
		switch op.phase {
		case 0:
			if !op.initialize {
				op.phase = 4
				continue
			}
			state.materials, state.materialsAllocated = nil, true
			op.walk = newCurrentEntityAlphaWalk(op.tree, op.root)
			op.phase = 1
		case 1:
			if err := op.walk.visit(func(node *plotCurrentAV) error {
				if node.geometry == nil {
					return nil
				}
				ref, err := currentEntityAlphaLocalProperty(node, 3)
				if err != nil || ref.IsNull() {
					return err
				}
				pointer := ref.ref.physicalProperty()
				for _, old := range state.materials {
					if old.ref.physicalProperty() == pointer {
						return nil
					}
				}
				state.materials = append(state.materials, ref)
				return nil
			}); err != nil {
				return op.fail(err)
			}
			op.walk = newCurrentEntityAlphaWalk(op.tree, op.root)
			op.phase = 2
		case 2:
			if err := op.walk.visit(func(node *plotCurrentAV) error {
				ref, err := currentEntityAlphaLocalProperty(node, 9)
				if err != nil || ref.IsNull() {
					return err
				}
				return ref.MaskFlags(0xffc1, 1)
			}); err != nil {
				return op.fail(err)
			}
			op.walk = nil
			op.phase = 3
		case 3:
			*op.flags |= 0x10
			op.phase = 4
		case 4:
			if !state.materialsAllocated {
				return op.fail(unsupportedCurrent("entity alpha reached unknown Entity+6C"))
			}
			for op.material < len(state.materials) {
				if err := state.materials[op.material].SetMaterialAlpha(op.value); err != nil {
					return op.fail(err)
				}
				op.material++
			}
			if op.value < 1 {
				op.phase = 5
			} else if state.alpha.IsNull() {
				op.close()
				return nil
			} else {
				op.phase = 11
			}
		case 5:
			if !state.alpha.IsNull() {
				op.phase = 7
				continue
			}
			if op.tree.effects == nil {
				return op.fail(unsupportedCurrent("entity alpha constructor lacks its actual process"))
			}
			ref, err := op.tree.effects.NewCurrentProperty("NiAlphaProperty")
			if err != nil {
				return op.fail(err)
			}
			state.alpha = ref
			op.phase = 6
		case 6:
			if err := op.tree.AttachPropertyReference(op.root, state.alpha); err != nil {
				return op.rememberInner(err, 7)
			}
			op.phase = 7
		case 7:
			if err := state.alpha.MaskFlags(0xffff, 1); err != nil {
				return op.fail(err)
			}
			op.phase = 8
		case 8:
			if err := state.alpha.MaskFlags(0xffed, 0x000c); err != nil {
				return op.fail(err)
			}
			op.phase = 9
		case 9:
			if err := state.alpha.MaskFlags(0xfeff, 0x00e0); err != nil {
				return op.fail(err)
			}
			op.phase = 10
		case 10:
			if err := state.alpha.MaskFlags(0xfdff, 0); err != nil {
				return op.fail(err)
			}
			op.phase = 13
		case 11:
			list, err := op.tree.mutablePropertyList(op.root)
			if err != nil {
				return op.fail(err)
			}
			if err := list.beginPropertyTypeRemoval(0); err != nil {
				return op.rememberInner(err, 12)
			}
			op.phase = 12
		case 12:
			state.alpha = CurrentPropertyReference{}
			op.phase = 13
		case 13:
			if err := op.tree.PrepareUnitProperties(op.root); err != nil {
				errors.As(err, &op.properties)
				return op.fail(err)
			}
			op.close()
			return nil
		default:
			return op.fail(unsupportedCurrent("entity alpha continuation has an invalid phase"))
		}
	}
}

type currentEntityAlphaWalkFrame struct {
	tree     *CurrentTree
	object   int
	node     *plotCurrentAV
	entered  bool
	nodeRead bool
	isNode   bool
	next     int
}
type currentEntityAlphaWalk struct {
	frames []currentEntityAlphaWalkFrame
	active map[*plotCurrentAV]bool
}

func newCurrentEntityAlphaWalk(tree *CurrentTree, root int) *currentEntityAlphaWalk {
	return &currentEntityAlphaWalk{frames: []currentEntityAlphaWalkFrame{{tree: tree, object: root, node: tree.nodes[root]}}, active: make(map[*plotCurrentAV]bool)}
}
func (w *currentEntityAlphaWalk) visit(callback func(*plotCurrentAV) error) error {
	for len(w.frames) != 0 {
		frame := &w.frames[len(w.frames)-1]
		node := frame.node
		if !frame.entered {
			if frame.tree == nil || !frame.tree.valid(frame.object) || frame.tree.nodes[frame.object] != node ||
				node == nil || node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal || w.active[node] {
				return unsupportedCurrent("entity alpha walk requires its noncyclic live physical AV")
			}
			w.active[node] = true
			if err := callback(node); err != nil {
				return err
			}
			frame.entered = true
		}
		if !frame.nodeRead {
			frame.isNode = frame.tree.IsNode(frame.object)
			frame.nodeRead = true
		}
		if frame.isNode {
			count, err := currentAVChildSlotCount(node)
			if err != nil {
				return err
			}
			if frame.next < count {
				id := node.children[frame.next]
				child, err := currentAVChild(node, id)
				if err != nil {
					return err
				}
				if child == nil {
					frame.next++
					continue
				}
				w.frames = append(w.frames, currentEntityAlphaWalkFrame{tree: currentAVNamespace(node), object: id, node: child})
				continue
			}
		}
		delete(w.active, node)
		w.frames = w.frames[:len(w.frames)-1]
		if len(w.frames) != 0 {
			w.frames[len(w.frames)-1].next++
		}
	}
	w.active = nil
	return nil
}

func currentEntityAlphaLocalProperty(node *plotCurrentAV, target uint32) (CurrentPropertyReference, error) {
	state, err := node.unitLocalProperties()
	if err != nil {
		return CurrentPropertyReference{}, err
	}
	if !state.physical || state.retired || state.mutation != nil || state.copyPending != nil || state.shadowPending != nil {
		return CurrentPropertyReference{}, unsupportedCurrent("entity alpha local lookup requires its completed physical list")
	}
	for _, ref := range state.local {
		p := ref.physicalProperty()
		if p == nil {
			if ref.present() || ref.texturingPointer != nil {
				return CurrentPropertyReference{}, unsupportedCurrent("entity alpha reached an unconstructed local property")
			}
			continue
		}
		if p.terminal || p.retired {
			return CurrentPropertyReference{}, unsupportedCurrent("entity alpha reached a terminal local property")
		}
		kind, err := currentPropertyType(p.kind)
		if err != nil {
			return CurrentPropertyReference{}, err
		}
		if uint32(kind) == target {
			return CurrentPropertyReference{ref}, nil
		}
	}
	return CurrentPropertyReference{}, nil
}

func (s *currentUnitProperties) beginPropertyTypeRemoval(target uint32) error {
	if s == nil || !s.physical || s.retired || s.mutation != nil || s.copyPending != nil || s.shadowPending != nil {
		return unsupportedCurrent("property type removal must finish the existing physical list call")
	}
	s.mutation = &currentPropertyListMutation{byType: true, targetType: target}
	if err := s.finishPropertyMutation(); err != nil {
		return &CurrentPropertyListCleanupError{cause: err, state: s, operation: s.mutation}
	}
	return nil
}
func (s *currentUnitProperties) finishPropertyTypeScan() error {
	op := s.mutation
	for !op.scanDone {
		switch op.scanPhase {
		case 0:
			if op.scanNext >= len(s.local) {
				op.done, s.mutation = true, nil
				return nil
			}
			op.ref = s.local[op.scanNext]
			op.scanNext++
			p := op.ref.physicalProperty()
			if p == nil {
				if op.ref.present() || op.ref.texturingPointer != nil {
					op.scanRefusal = unsupportedCurrent("property type scan reached an unconstructed pointer")
					op.scanPhase = 4
					return op.scanRefusal
				}
				continue
			}
			op.scanPhase = 1
		case 1:
			if err := retainCurrentProperty(op.ref.physicalProperty()); err != nil {
				op.scanRefusal, op.scanPhase = err, 4
				return err
			}
			op.scanPhase = 2
		case 2:
			target, err := currentPropertyType(op.ref.physicalProperty().kind)
			if err != nil {
				op.scanRefusal, op.scanPhase = err, 3
				return err
			}
			if uint32(target) == op.targetType {
				op.scanDone, op.phase = true, 1
				return nil
			}
			op.scanPhase = 3
		case 3:
			if err := releaseCurrentProperty(op.ref.physicalProperty()); err != nil {
				return err
			}
			if op.scanRefusal != nil {
				op.scanPhase = 4
			} else {
				op.ref, op.scanPhase = currentUnitPropertyRef{}, 0
			}
		case 4:
			op.done, s.mutation = true, nil
			return nil
		default:
			return unsupportedCurrent("property type scan has an invalid continuation")
		}
	}
	return nil
}
