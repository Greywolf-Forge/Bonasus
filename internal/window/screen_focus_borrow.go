//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gfc"
)

type screenFocusNode struct {
	node nodeRef
	id   uint64
}

type screenFocusBorrow struct {
	tree    *DialogTree
	frame   *gfc.Frame
	key     controlKey
	name    string
	path    []screenFocusNode
	mount   []screenFocusNode
	mounted bool
}

func (r *screenFocusBorrow) failure(reason string) error {
	return fmt.Errorf("Screen focus borrow %d/%d %q: %s", r.key.screen, r.key.allocation, r.name, reason)
}

func (r *screenFocusBorrow) source() error {
	if err := r.tree.nativeError(); err != nil {
		return err
	}
	if r.tree.frame != r.frame || !r.frame.HasAllocation(r.key.screen, r.name, r.key.allocation) {
		return r.failure("source allocation changed in the Draw publication")
	}
	return errors.Join(r.tree.window.guiFailure, r.tree.window.drawFailure)
}

func (r *screenFocusBorrow) check() error {
	if err := r.source(); err != nil {
		return err
	}
	if len(r.path) == 0 || len(r.mount) < 2 {
		return r.failure("incomplete physical receipt")
	}
	if r.tree.root != r.mount[1].node {
		return r.failure("publication root changed")
	}
	s := scene{w: r.tree.window}
	chain := make([]screenFocusNode, 0, len(r.path)+len(r.mount))
	chain = append(chain, r.path...)
	chain = append(chain, r.mount...)
	for i, expected := range chain {
		node := s.objectByID(expected.id)
		if s.err != nil {
			return s.err
		}
		if node == nil || node != expected.node {
			return r.failure("physical allocation retired or replaced")
		}
		if i+1 < len(chain) {
			parent := s.nodeParent(node)
			if s.err != nil {
				return s.err
			}
			if parent != chain[i+1].node {
				return r.failure("physical parent changed")
			}
		} else if !r.mounted {
			if parent := s.nodeParent(node); s.err != nil {
				return s.err
			} else if parent != nil {
				return r.failure("candidate root is no longer detached")
			}
		}
	}
	return r.source()
}

func (s *scene) focusNode(node nodeRef) screenFocusNode {
	return screenFocusNode{node: node, id: uint64(s.integer(node, "get_instance_id"))}
}

func (s *scene) recordScreenFocus(root, content, receiver nodeRef, scr gfc.Screen, widget gfc.ScreenWidget) {
	if !s.checkNativeGuard() {
		return
	}
	r := &screenFocusBorrow{tree: s.tree, frame: s.tree.frame,
		key: controlKey{scr.Handle(), widget.Allocation()}, name: widget.Name}

	last := s.focusNode(content)
	node := s.focusNode(receiver)
	seen := make(map[uint64]bool)
	for s.err == nil {
		if node.id == 0 || node.node == nil || seen[node.id] {
			s.err = r.failure("receiver has no finite owned path to its content")
			return
		}
		seen[node.id] = true
		r.path = append(r.path, node)
		if node == last {
			break
		}
		parent := s.nodeParent(node.node)
		if s.err != nil {
			return
		}
		if parent == nil {
			s.err = r.failure("receiver is outside its publication content")
			return
		}
		node = s.focusNode(parent)
	}
	r.mount = []screenFocusNode{s.focusNode(root), s.focusNode(s.tree.root)}
	if s.err != nil {
		return
	}
	if s.err = r.check(); s.err != nil {
		return
	}
	s.tree.drawFocus = append(s.tree.drawFocus, r)
	view := *s
	outer := s.nativeGuard
	view.nativeGuard = func() error {
		if outer != nil {
			if err := outer(); err != nil {
				return err
			}
		}
		return r.check()
	}
	view.set(receiver, "set_focus_mode", 2)
	s.err = view.err
}

func (s *scene) verifyScreenFocus(screen uint64) {
	for _, r := range s.tree.drawFocus {
		if s.err == nil && r.key.screen == screen {
			s.err = r.check()
		}
	}
}

func (t *DialogTree) mountDrawFocus(s *scene, swap *guiRootSwap) {
	root := swap.root
	if root == nil {
		root = swap.candidate
	}
	for _, r := range t.drawFocus {
		if s.err != nil {
			return
		}
		screen, ok := swap.nextRoots[r.key.screen]
		layer, hasLayer := t.screenLayers[r.key.screen]
		content := r.path[len(r.path)-1]
		if !ok || !hasLayer || layer.content != content.node || layer.id != content.id {
			s.err = r.failure("swap has no matching Screen content")
			return
		}
		r.mount = []screenFocusNode{{node: screen.node, id: screen.id}, s.focusNode(root), s.focusNode(swap.parent)}
		r.mounted = true
	}
}

func (s *scene) guardDrawFocus() {
	if len(s.tree.drawFocus) == 0 {
		return
	}
	owner, outer := s.tree, s.nativeGuard
	s.nativeGuard = func() error {
		if outer != nil {
			if err := outer(); err != nil {
				return err
			}
		}
		return owner.checkDrawFocus()
	}
	s.checkNativeGuard()
}

func (s *scene) presentScreenFocus() {
	for _, r := range s.tree.drawFocus {
		if !s.checkNativeGuard() {
			return
		}
		target := s.objectByID(r.path[0].id)
		if s.integer(target, "is_visible_in_tree") != 0 {
			s.w.noteGUIEffect()
			s.set(target, "grab_focus")
		}
	}
}

func (t *DialogTree) checkDrawFocus() error {
	if t == nil {
		return nil
	}

	for _, r := range t.drawFocus {
		if err := r.check(); err != nil {
			return err
		}
	}
	return nil
}

func (t *DialogTree) closeDrawFocus() (lookupErr, retirementErr error) {
	for _, r := range t.drawFocus {
		for i := len(r.path) - 1; i >= 0; i-- {
			s := scene{w: t.window}
			expected := r.path[i]
			node := s.objectByID(expected.id)
			if s.err == nil && node != nil {
				if node != expected.node {
					s.err = r.failure("cleanup ID now resolves to another object")
				} else {
					retirementErr = errors.Join(retirementErr, t.window.destroySceneNode(node))
				}
			}
			lookupErr = errors.Join(lookupErr, s.err)
		}
	}
	if lookupErr == nil {
		t.drawFocus = nil
	}
	return lookupErr, retirementErr
}
