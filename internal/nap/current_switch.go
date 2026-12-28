// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentSwitch struct {
	selected   int
	flags      uint16
	time       float32
	generation uint32
	stamps     []uint32
}

func (s *CurrentTree) NewSwitchNode() int {
	id := s.NewNode("")
	s.nodes[id].record.Type = "NiSwitchNode"
	s.nodes[id].initCurrentSwitch()
	return id
}

func (n *plotCurrentAV) initCurrentSwitch() {
	n.switchState = &currentSwitch{selected: -1, flags: 3, generation: 1, stamps: make([]uint32, 0, 1)}
}

func (n *plotCurrentAV) setCurrentSwitchSlot(slot int) {
	sw := n.switchState
	if sw == nil {
		return
	}
	sw.generation = 1
	if slot >= cap(sw.stamps) {
		next := make([]uint32, len(sw.stamps), slot+1)
		copy(next, sw.stamps)
		sw.stamps = next
	}
	if slot >= len(sw.stamps) {
		sw.stamps = sw.stamps[:slot+1]
	}
	sw.stamps[slot] = 0
}

func (n *plotCurrentAV) liveCurrentSwitch() error {
	if n != nil && n.lod != nil && n.lod.dataRetainPending {
		return unsupportedCurrent("CURRENT NiLOD Data assignment still awaits its physical retain")
	}
	life, err := currentAVLifetimeOf(n)
	if err != nil {
		return err
	}
	if n.switchState == nil || life.terminal || life.references == 0 {
		return errors.New("physical Switch operation reached a terminal or unowned receiver")
	}
	return nil
}

func (s *CurrentTree) reachedSwitch(id int) error {
	n := s.nodes[id]
	switch {
	case n.origin == nil || !n.origin.physicalSource:
		return nil
	case n.effectSnapshot:
		return s.requirePlotExecutionUpdateAV(id)
	}
	return n.liveCurrentSwitch()
}

func (n *plotCurrentAV) checkCurrentSwitchSelection() error {
	if n.origin != nil && n.origin.physicalSource && n.switchState != nil &&
		n.switchState.selected >= int(n.childCapacity) {
		return unsupportedCurrent("physical Switch selection %d is outside its physical child allocation %d", n.switchState.selected, n.childCapacity)
	}
	return nil
}

func (n *plotCurrentAV) attachedSlot(slot int) {
	sw := n.switchState
	if sw == nil {
		return
	}
	if slot == len(sw.stamps) {
		sw.stamps = append(sw.stamps, 0)
	} else {
		sw.stamps[slot] = 0
	}
	if sw.selected < 0 {
		sw.selected = slot
	}
}
func (n *plotCurrentAV) selectedChild() int {
	sw := n.switchState
	if sw == nil || sw.selected < 0 || sw.selected >= len(n.children) {
		return -1
	}
	return n.children[sw.selected]
}

func (s *CurrentTree) Select(id, slot int) error {
	if !s.valid(id) || s.nodes[id].switchState == nil {
		return errors.New("CURRENT selection requires a switch node")
	}
	if slot < -1 || slot >= len(s.nodes[id].children) {
		return errors.New("CURRENT selection outside logical child slots")
	}
	s.nodes[id].switchState.selected = slot
	return nil
}

func (s *CurrentTree) SelectFrozen(id int, frozen bool) error {
	if !s.valid(id) || s.nodes[id].switchState == nil {
		return errors.New("Frozen requires a switch node")
	}
	count := 0
	for _, child := range s.nodes[id].children {
		if child >= 0 {
			count++
		}
	}
	if count <= 1 {
		return nil
	}
	slot := 0
	if frozen {
		slot = 1
	}
	return s.Select(id, slot)
}

func (s *CurrentTree) updateSelected(n *plotCurrentAV, op CurrentUpdate) error {
	if err := n.checkCurrentSwitchSelection(); err != nil {
		return err
	}
	child := n.selectedChild()
	if child < 0 || !op.VisitHidden && s.nodes[child].flags&1 != 0 {
		return nil
	}
	if err := s.Update(child, op); err != nil {
		return err
	}
	sw := n.switchState

	if sw.selected >= 0 && sw.selected < len(sw.stamps) {
		sw.stamps[sw.selected] = sw.generation
	}
	n.bound = s.nodes[child].bound
	return nil
}

func (s *CurrentTree) PrepareDraw(id int) error {
	return s.PrepareDrawFor(id, CurrentCullCamera{})
}

func (s *CurrentTree) PrepareDrawFor(id int, camera CurrentCullCamera) error {
	return s.prepareDraw(id, camera, func(root int, at float32, controllers bool) error {
		return s.Update(root, CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
	})
}

func (s *CurrentTree) PrepareDrawWith(id int, model func(int, float32, bool) error) error {
	return s.prepareDraw(id, CurrentCullCamera{}, model)
}

func (s *CurrentTree) prepareDraw(id int, camera CurrentCullCamera, model func(int, float32, bool) error) error {
	if model == nil {
		return errors.New("CURRENT late draw lacks its model receiver")
	}
	if !s.valid(id) {
		return errors.New("invalid CURRENT draw root")
	}
	n := s.nodes[id]
	if n.flags&1 != 0 {
		return nil
	}
	if n.lod != nil && n.lod.data != nil {
		if !camera.known {
			return unsupportedCurrent("CURRENT NiLOD cull requires its actual camera/selection provider")
		}
		if err := n.selectCurrentRange(camera); err != nil {
			return err
		}
	}
	if sw := n.switchState; sw != nil {
		if err := s.reachedSwitch(id); err != nil {
			return err
		}
		if err := n.checkCurrentSwitchSelection(); err != nil {
			return err
		}
		child := n.selectedChild()
		if child < 0 {
			return nil
		}
		if sw.stamps[sw.selected] != sw.generation {
			sw.stamps[sw.selected] = sw.generation
			if err := model(child, sw.time, sw.flags&2 != 0); err != nil {
				return err
			}
		}
		return s.prepareDraw(child, camera, model)
	}
	if err := n.prepareDeferredFiles(); err != nil {
		return err
	}
	if err := s.prepareReachedGeometry(id); err != nil {
		return err
	}
	for _, child := range n.children {
		if child >= 0 {
			if err := s.prepareDraw(child, camera, model); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *CurrentTree) Visible(id int) bool {
	if !s.valid(id) {
		return false
	}
	for {
		n := s.nodes[id]
		if n.flags&1 != 0 {
			return false
		}
		parent := n.parent
		if parent < 0 {
			return id == s.root
		}
		p := s.nodes[parent]
		if sw := p.switchState; sw != nil && p.selectedChild() != id {
			return false
		}
		id = parent
	}
}

func (s *CurrentTree) VisibleFrom(root, id int) bool {
	if !s.valid(root) || !s.valid(id) {
		return false
	}
	reached := false
	for steps := 0; steps <= len(s.nodes); steps++ {
		if id == root {
			reached = true
		}
		n := s.nodes[id]
		if n.flags&1 != 0 {
			return false
		}
		parent := n.parent
		if parent < 0 {
			return reached
		}
		if !s.valid(parent) {
			return false
		}
		p := s.nodes[parent]
		if sw := p.switchState; sw != nil && p.selectedChild() != id {
			return false
		}
		id = parent
	}
	return false
}
