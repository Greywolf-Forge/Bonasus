//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
	"fmt"
	"slices"
)

type nativeScreenRoot struct {
	node nodeRef
	id   uint64
}

type screenRootPlan struct {
	source    gfc.ScreenRoot
	candidate nodeRef
	root      nativeScreenRoot
	retained  bool
	content   nodeRef
}

func (s *scene) presentScreenRoot(node nodeRef, source gfc.ScreenRoot) {
	s.place(node, source.Rect)
	filter := 0
	if source.PassInput {
		filter = 2
	}
	s.set(node, "set_mouse_filter", filter)
	s.set(node, "set_visible", source.Active && !source.RootHidden)
}

func (t *DialogTree) appendScreen(frame *gfc.Frame) (bool, error) {
	screen, ok := frame.AppendedScreen(t.frame)
	if !ok || !t.popupMounted(frame) {
		return false, nil
	}
	if ready, err := t.canAppendScreen(screen); !ready || err != nil {
		return false, err
	}
	return true, t.mountAppendedScreen(frame, screen)
}

func (t *DialogTree) canAppendScreen(screen gfc.Screen) (bool, error) {
	if screen.Help.Configured {
		return false, nil
	}
	for _, widget := range screen.Widgets {
		switch widget.Kind {
		case "Panel", "Label", "Button", "MultilineText":
		default:
			return false, nil
		}
	}
	if idle, err := t.canUpdateControls(0); err != nil || !idle {
		return false, err
	}
	w := t.window
	s := scene{w: w, tree: t, nativeGuard: func() error { return w.guiFailure }}
	if focus := s.focusOwner(t.root); focus != nil && (focus == t.root || s.integer(t.root, "is_ancestor_of", focus) != 0) {
		return false, s.err
	}
	if !s.checkNativeGuard() {
		return false, s.err
	}
	return true, nil
}

func (t *DialogTree) mountAppendedScreen(frame *gfc.Frame, screen gfc.Screen) error {
	w := t.window
	s := scene{w: w, tree: t, paintFrame: frame, nativeGuard: func() error { return w.guiFailure }}

	w.noteGUIEffect()
	outer := s.add(t.root, "Control")
	if !s.checkNativeGuard() {
		return s.err
	}
	s.set(outer, "hide")

	above := len(w.screenRoots)
	if t.hudStatus.root != nil {
		above++
	}
	if t.hudMessages.panel != nil {
		above++
	}
	if m := t.tabMount; m != nil && m.aboveHUD != nil {
		above++
	}
	s.set(t.root, "move_child", outer, above)
	w.screenRoots[screen.Handle()] = nativeScreenRoot{node: outer, id: uint64(s.integer(outer, "get_instance_id"))}
	t.presentPaint(frame)
	t.report.Widgets = t.baseWidgets
	t.report.Textures = t.report.Textures[:t.baseTextures:t.baseTextures]
	s.drawScreen(outer, screen, &t.report, t.signal, &t.help)
	if !s.checkNativeGuard() {
		return s.err
	}
	t.baseTextures, t.baseWidgets = len(t.report.Textures), t.report.Widgets
	t.reportHelp()
	s.presentScreenRoot(outer, gfc.ScreenRoot{Handle: screen.Handle(), Rect: screen.Rect, Active: screen.Active,
		RootHidden: screen.RootHidden, PassInput: screen.PassInput})
	if !s.checkNativeGuard() {
		return s.err
	}
	w.buttonPointer, w.alternatePointer = buttonPointer{}, buttonPointer{}
	if err := t.refreshButtonVisuals(&s); err != nil {
		return err
	}
	w.scrollFrame = frame
	t.report.RootUpdates++
	return w.refreshCursor()
}

func (swap *guiRootSwap) prepareScreens(s *scene) {
	sources := swap.incoming.frame.ScreenRoots()
	children := s.children(swap.candidate)
	if s.err != nil {
		return
	}
	if len(sources) != len(children) {
		s.err = errors.New("candidate ordinary Screen root inventory differs from Frame")
		return
	}
	sameSource := swap.incoming.frame.SameOwner(swap.window.screenRootFrame)
	swap.nextRoots = make(map[uint64]nativeScreenRoot, len(sources))
	for i, source := range sources {
		p := screenRootPlan{source: source, candidate: children[i]}
		p.root, p.retained = swap.window.screenRoots[source.Handle]
		p.retained = p.retained && sameSource
		if !p.retained {
			p.root = nativeScreenRoot{node: p.candidate, id: uint64(s.integer(p.candidate, "get_instance_id"))}
		}
		content := s.children(p.candidate)
		want := 0
		if source.Active {
			want = 1
		}
		if len(content) != want {
			s.err = errors.Join(s.err, fmt.Errorf("Screen %d has %d candidate contents, want %d", source.Handle, len(content), want))
			return
		}
		if want != 0 {
			p.content = content[0]
		}
		swap.plans = append(swap.plans, p)
		swap.nextRoots[source.Handle] = p.root
	}
}

func (swap *guiRootSwap) detachScreenContents(s *scene) {
	keep := make(map[nodeRef]bool, len(swap.plans))
	for _, p := range swap.plans {
		if p.retained {
			keep[p.root.node] = true
		}
	}
	if swap.aboveHUD != nil {
		keep[swap.aboveHUD] = true
	}
	move := func(node nodeRef) {
		s.set(node, "reparent", swap.retired, false)

		s.set(swap.retired, "move_child", node, 0)
		s.checkNativeGuard()
	}
	for i := len(swap.oldChildren) - 1; i >= 0 && s.err == nil; i-- {
		root := swap.oldChildren[i]
		if !keep[root] {
			move(root)
			continue
		}
		if root == swap.aboveHUD {
			continue
		}
		children := s.children(root)
		for j := len(children) - 1; j >= 0 && s.err == nil; j-- {
			move(children[j])
		}
	}
}

func (swap *guiRootSwap) mountScreenContents(s *scene) {
	for i, p := range swap.plans {
		if p.retained {

			if p.content != nil {
				s.set(p.content, "reparent", p.root.node, false)
			}
			s.presentScreenRoot(p.root.node, p.source)
		} else {
			s.set(p.candidate, "reparent", swap.root, false)
		}
		s.set(swap.root, "move_child", p.root.node, i)
		s.checkNativeGuard()
		if s.err != nil {
			return
		}
	}
	swap.window.screenRoots = swap.nextRoots
}

func (w *Window) validateScreenRoots(s *scene, previous *DialogTree) {
	children := s.children(w.guiRoot)
	if s.err != nil {
		return
	}

	expected := len(w.screenRoots)
	if previous != nil {
		if m := previous.tabMount; m != nil && m.aboveHUD != nil {
			if !slices.Contains(children, m.aboveHUD) {
				s.err = errors.New("floating window layer left its GFC root")
				return
			}
			expected++
		}
		if status := previous.hudStatus.root; status != nil {
			if !slices.Contains(children, status) {
				s.err = errors.New("HUD status left its GFC root")
				return
			}
			expected++
		}

		if panel := previous.hudMessages.panel; panel != nil {
			if panel.parent != w.guiRoot || !slices.Contains(children, panel.box) {
				s.err = errors.New("HUD message panel left its GFC root")
				return
			}
			expected++
		}
		tips := &previous.staticTips
		if tips.surface != nil && tips.current != nil && tips.current.screenContent == nil {
			for _, child := range children {
				if child == tips.surface {
					expected++
					break
				}
			}
		}
	}
	if len(children) != expected {
		s.err = fmt.Errorf("unowned contents remain in the shared GFC root (children=%d expected=%d)", len(children), expected)
		return
	}
	if previous != nil && len(w.screenRoots) != 0 && !previous.frame.SameOwner(w.screenRootFrame) {
		s.err = errors.New("ordinary Screen roots belong to another Frame source")
		return
	}
	actual := make(map[nodeRef]bool, len(children))
	for _, child := range children {
		actual[child] = true
	}
	for handle, root := range w.screenRoots {
		node := s.objectByID(root.id)
		if node == nil || node != root.node || !actual[node] || s.nodeParent(node) != w.guiRoot {
			s.err = errors.Join(s.err, fmt.Errorf("ordinary Screen %d allocation or parent changed", handle))
			return
		}
		content := s.children(node)
		var layer screenLayer
		var hasContent bool
		if previous != nil {
			layer, hasContent = previous.screenLayers[handle]
		}
		want := 0
		if hasContent {
			want = 1
		}
		if len(content) != want || hasContent && (content[0] != layer.content || s.objectByID(layer.id) != layer.content) {
			s.err = errors.Join(s.err, fmt.Errorf("ordinary Screen %d has foreign or retired content", handle))
			return
		}
	}
}

func (w *Window) destroyChildren(s *scene, parent nodeRef) error {
	if parent == nil {
		return nil
	}
	var err error
	for {
		count := s.integer(parent, "get_child_count")
		if s.err != nil || count == 0 {
			break
		}
		child := s.child(parent, count-1)
		if s.err != nil {
			break
		}
		w.noteGUIEffect()
		err = errors.Join(err, w.destroySceneNode(child))
	}
	return errors.Join(err, s.err)
}

func (w *Window) retireScreenRoots() error {

	w.screenRoots, w.screenRootFrame = nil, nil
	s := scene{w: w}
	err := w.destroyChildren(&s, w.guiRoot)
	if s.err != nil {
		w.guiFailure = errors.Join(w.guiFailure, s.err)
		err = errors.Join(err, w.destroySceneNode(w.guiRoot))
		w.guiRoot, w.guiRootParent = nil, nil
	}
	return err
}

func (w *Window) EndWorldScreens(current *gfc.Frame) error {
	if err := w.check(); err != nil {
		return err
	}
	if w.guiFailure != nil {
		return w.guiFailure
	}
	if w.gui != nil || w.guiDrawEffect != nil || w.nativeCallDepth != 0 || w.nativeDraining {
		return errors.New("cannot end world screens during a live GFC presentation")
	}

	if source := w.screenRootFrame; source != nil {
		if !source.SameOwner(current) || current.Revision() < source.Revision() {
			return errors.New("world screen retirement requires the current GFC owner")
		}
		for _, root := range current.ScreenRoots() {
			if _, exists := w.screenRoots[root.Handle]; exists {
				return fmt.Errorf("world screen %d is still registered", root.Handle)
			}
		}
	}
	s := scene{w: w}
	w.validateGUIRoot(&s, nil)
	if s.err != nil {
		return s.err
	}

	w.scrollFrame, w.scrollPositions = nil, nil
	w.disabledCells.commit(nil, nil)
	w.disabledCells.pulses = nil
	w.buttonPointer, w.alternatePointer = buttonPointer{}, buttonPointer{}
	w.sliderPointer, w.windowDrag = sliderPointer{}, nil
	w.pendingRelease, w.nativeButtonEdge = nil, nil
	var retired error
	drain := w.withNativeCall(func() { retired = w.retireScreenRoots() })
	return errors.Join(retired, drain, w.guiFailure)
}

func (t *DialogTree) closeScreenContents() error {
	w := t.window
	if w.guiFailure != nil {
		return w.retireScreenRoots()
	}
	s := scene{w: w}
	roots := make(map[uint64]bool, len(w.screenRoots))
	for _, root := range w.screenRoots {
		roots[root.id] = true
	}
	var ids []uint64
	for _, child := range s.children(w.guiRoot) {
		ids = append(ids, uint64(s.integer(child, "get_instance_id")))
	}
	var err error
	for i := len(ids) - 1; i >= 0 && s.err == nil; i-- {
		node := s.objectByID(ids[i])
		if node == nil {
			continue
		}
		if roots[ids[i]] {
			s.set(node, "hide")
			err = errors.Join(err, w.destroyChildren(&s, node))
		} else {
			err = errors.Join(err, w.destroySceneNode(node))
		}
	}

	if closeErr := errors.Join(s.err, t.callbackError()); closeErr != nil {
		w.guiFailure = errors.Join(w.guiFailure, closeErr)
	}
	if w.guiFailure != nil {
		err = errors.Join(err, w.retireScreenRoots())
	}
	return errors.Join(err, s.err)
}
