//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

type guiRootSwap struct {
	aboveHUD                         nodeRef
	window                           *Window
	incoming, previous               *DialogTree
	parent, candidate, root, retired nodeRef
	oldChildren                      []nodeRef
	plans                            []screenRootPlan
	nextRoots                        map[uint64]nativeScreenRoot
	started                          bool
	candidateOwned                   bool
}

func (s *scene) children(n nodeRef) []nodeRef {
	count := s.integer(n, "get_child_count")
	if s.err != nil {
		return nil
	}
	children := make([]nodeRef, 0, count)
	for i := 0; i < count && s.err == nil; i++ {
		children = append(children, s.child(n, i))
	}
	return children
}

func (s *scene) child(n nodeRef, index int) nodeRef {
	if s.err != nil {
		return nil
	}
	var out unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_borrow_child(s.w.native, unsafe.Pointer(n), C.int64_t(index), &out, &failure) == 0 {
		s.err = fmt.Errorf("borrow native child %d: %s", index, C.GoString(&failure.text[0]))
		return nil
	}
	return nodeRef(out)
}

func (swap *guiRootSwap) finishNativeRetirement() error {

	retired := swap.retired
	swap.retired = nil
	err := swap.window.destroySceneNode(retired)
	if swap.candidateOwned {
		candidate := swap.candidate
		swap.candidate, swap.candidateOwned = nil, false
		err = errors.Join(err, swap.window.destroySceneNode(candidate))
	}
	return errors.Join(err, swap.previous.callbackError(), swap.incoming.callbackError())
}

func (w *Window) prepareGUIRoot(s *scene, incoming, previous *DialogTree, parent nodeRef) *guiRootSwap {
	swap := &guiRootSwap{window: w, incoming: incoming, previous: previous, parent: parent, candidate: incoming.root, root: w.guiRoot}

	w.nativeRetirements = append(w.nativeRetirements, swap)
	if swap.root == nil {
		if previous != nil {
			s.err = errors.New("accepted GFC tree has no Window root")
		}
	} else {
		if s.borrowedNode(swap.root, "get_parent") != parent {
			s.err = errors.Join(s.err, errors.New("shared GFC root moved outside its Window mount"))
			return swap
		}
		if previous != nil && previous.root != swap.root {
			s.err = errors.New("accepted GFC tree does not own the shared Window root")
			return swap
		}
		swap.oldChildren = s.children(swap.root)

		swap.retired = s.make("Node")
	}
	swap.prepareScreens(s)
	return swap
}

func (swap *guiRootSwap) commit(s *scene) {
	if s.err != nil {
		return
	}
	swap.started = true
	w := swap.window
	w.noteGUIEffect()
	if swap.root == nil {
		s.set(swap.parent, "add_child", swap.candidate)
		w.guiRoot, w.guiRootParent = swap.candidate, swap.parent
		s.checkNativeGuard()
		if s.err == nil {
			w.screenRoots = swap.nextRoots
		}
		return
	}

	w.gui = nil
	swap.detachScreenContents(s)
	if s.err != nil {

		return
	}
	if swap.previous != nil {
		swap.previous.root = swap.retired
		swap.retired = nil
	}
	swap.incoming.root = swap.root
	swap.candidateOwned = true
	swap.mountScreenContents(s)

	s.set(swap.parent, "move_child", swap.root, -1)
}

func (t *DialogTree) closeRoot() error {
	if t.root != t.window.guiRoot {
		return t.window.destroySceneNode(t.root)
	}
	return t.closeScreenContents()
}

func (w *Window) validateGUIRoot(s *scene, previous *DialogTree) {
	if w.guiRoot == nil {
		if previous != nil || len(w.screenRoots) != 0 {
			s.err = errors.New("accepted GFC tree has no Window root")
		}
		return
	}
	var parent unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return
	}
	if nodeRef(parent) != w.guiRootParent {
		s.err = errors.New("shared GFC root belongs to another native scene")
		return
	}
	if s.borrowedNode(w.guiRoot, "get_parent") != w.guiRootParent {
		s.err = errors.Join(s.err, errors.New("shared GFC root moved outside its Window mount"))
		return
	}
	if previous != nil && previous.root != w.guiRoot {
		s.err = errors.New("accepted GFC tree does not own the shared Window root")
		return
	}
	w.validateScreenRoots(s, previous)
}

func (w *Window) noteGUIEffect() {
	if w.guiDrawEffect != nil {
		*w.guiDrawEffect = true
	}
}

func (t *DialogTree) callbackError() error {
	if t == nil {
		return nil
	}
	if t.popup != nil {
		return errors.Join(t.inputError, t.popup.inputError)
	}
	return t.inputError
}

func (s *scene) objectByID(id uint64) nodeRef {
	if s.err != nil {
		return nil
	}
	buf := s.w.borrowSceneCall("", 0)
	defer s.w.releaseSceneCall(buf)
	if C.x5_scene_object_by_id(s.w.native, C.uint64_t(id), &buf.out, &buf.failure) == 0 {
		s.err = errors.New(C.GoString(&buf.failure.text[0]))
	}
	return nodeRef(buf.out)
}

func (s *scene) sceneParent() nodeRef {
	if s.err != nil {
		return nil
	}
	var out unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_parent(s.w.native, &out, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
	return nodeRef(out)
}

func (s *scene) nodeParent(node nodeRef) nodeRef {
	if s.err != nil {
		return nil
	}
	var out unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_node_parent(s.w.native, unsafe.Pointer(node), &out, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
	return nodeRef(out)
}
