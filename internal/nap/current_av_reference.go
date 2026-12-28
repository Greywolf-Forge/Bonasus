// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentAVReference struct{ node *plotCurrentAV }

func (s *CurrentTree) AVReference(object int) (CurrentAVReference, error) {
	if s == nil || !s.valid(object) {
		return CurrentAVReference{}, errors.New("invalid CURRENT AV reference")
	}
	ref := CurrentAVReference{node: s.nodes[object]}
	if err := ref.live(); err != nil {
		return CurrentAVReference{}, err
	}
	if state := ref.node.effectLifetime; state != nil {
		state.namespace = s
	}
	return ref, nil
}

func (i *CurrentImport) AVReference(occurrence int) (CurrentAVReference, error) {
	if i == nil || i.tree == nil || occurrence < 0 || occurrence >= len(i.occurrences) {
		return CurrentAVReference{}, errors.New("invalid CURRENT AV occurrence")
	}
	return i.tree.AVReference(i.occurrences[occurrence])
}

func (r CurrentAVReference) live() error {
	if r.node == nil || r.node.record == nil || r.node.replaced {
		return errors.New("CURRENT AV reference has no physical object")
	}
	if r.node.effectSnapshot {
		return unsupportedCurrent("CURRENT AV snapshot is not a live physical reference")
	}
	if r.node.effectLifetime != nil && r.node.effectLifetime.retired {
		return errors.New("CURRENT AV has been destroyed")
	}
	return nil
}

func (r CurrentAVReference) Resolve() (*CurrentTree, int, error) {
	if err := r.live(); err != nil {
		return nil, -1, err
	}
	if r.node.origin != nil {
		return (CurrentEffectReference{node: r.node}).retainedOwner()
	}

	state := r.node.effectLifetime
	if state != nil && state.namespace != nil {
		for object, node := range state.namespace.nodes {
			if node == r.node && state.namespace.valid(object) {
				return state.namespace, object, nil
			}
		}
	}
	return nil, -1, errors.New("CURRENT AV has no current namespace")
}

func (r CurrentAVReference) UpdateSelected(at float32, controllers bool) error {
	if _, err := currentAVLifetimeOf(r.node); err != nil {
		return err
	}
	tree, object, err := r.Resolve()
	if err != nil {
		return err
	}
	return tree.updateAV(object, CurrentUpdate{Time: at, Controllers: controllers}, false)
}

func (r CurrentAVReference) PhysicalGeometryData() (*CurrentGeometryData, error) {
	if err := r.live(); err != nil {
		return nil, err
	}
	if r.node.geometry == nil {
		return nil, unsupportedCurrent("physical Data read requires its actual Geometry")
	}
	if r.node.geometry.particleData != nil {
		return nil, unsupportedCurrent("physical Geometry Data read requires its typed particle receiver")
	}
	return r.node.geometry.data, nil
}

func (r CurrentAVReference) IsNull() bool  { return r.node == nil }
func (r CurrentAVReference) Retain() error { return retainCurrentAV(r.node) }
func (r CurrentAVReference) Release() error {
	if err := r.live(); err != nil {
		return err
	}
	return releaseCurrentAV(r.node)
}
func (r CurrentAVReference) ReferenceCount() (uint32, error) {
	state, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return 0, err
	}
	return state.references, nil
}

func (r CurrentAVReference) FinishRelease() error {
	if r.IsNull() {
		return nil
	}
	if r.node.effectSnapshot || r.node.effectLifetime == nil {
		return unsupportedCurrent("CURRENT AV has no terminal physical owner")
	}
	state := r.node.effectLifetime
	if state.retired && !currentAVFxWidgetTerminalPending(state) {
		return nil
	}
	if !state.terminal || state.references != 0 {
		return errors.New("CURRENT AV has not reached terminal release")
	}
	return finishCurrentAVTerminal(r.node, state)
}

type CurrentAVSlot struct {
	node          *plotCurrentAV
	pendingRetain bool
}

func (s *CurrentAVSlot) Borrow() CurrentAVReference {
	if s == nil {
		return CurrentAVReference{}
	}
	return CurrentAVReference{node: s.node}
}

func (s *CurrentAVSlot) Set(ref CurrentAVReference) error {
	if s == nil {
		return errors.New("nil CURRENT AV owner slot")
	}
	if ref.node != nil && ref.node.effectSnapshot {
		return unsupportedCurrent("an immutable AV snapshot cannot own a native object")
	}
	if s.pendingRetain {
		if err := retainCurrentAV(s.node); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	if s.node == ref.node {
		if s.node != nil && s.node.effectLifetime != nil && s.node.effectLifetime.terminal {
			return unsupportedCurrent("CURRENT AV owner is pending terminal release")
		}
		return nil
	}
	if ref.node != nil {
		if err := ref.live(); err != nil {
			return err
		}
	}

	if s.node != nil {
		if err := releaseCurrentAV(s.node); err != nil {
			return err
		}
	}
	s.node = ref.node
	if s.node != nil {
		s.pendingRetain = true
		if err := retainCurrentAV(s.node); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}

func (s *CurrentAVSlot) Clear() error { return s.Set(CurrentAVReference{}) }
