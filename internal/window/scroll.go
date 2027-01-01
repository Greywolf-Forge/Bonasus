//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
)

type scrollPosition struct {
	edit       *staticEditState
	multiWidth int32
	name       string
	request    uint64
	x, y       int
}
type scrollNode struct {
	read    func() scrollPosition
	control nodeRef
	key     controlKey
	panel   *tabScrollClient
}

func (w *Window) collectScroll(frame *gfc.Frame, previous *DialogTree) (map[controlKey]scrollPosition, error) {
	next := make(map[controlKey]scrollPosition)
	if !frame.SameOwner(w.scrollFrame) {
		return next, nil
	}
	for key, position := range w.scrollPositions {
		if frame.HasAllocation(key.screen, position.name, key.allocation) {
			next[key] = position
		}
	}
	if previous == nil || previous.atStep == w.uiSteps || !frame.SameOwner(previous.frame) {
		return next, nil
	}
	s := scene{w: w}
	for _, n := range previous.scrolls {
		position, ok := next[n.key]
		if !ok {
			continue
		}
		if c := n.panel; c != nil {
			position.x, position.y = int(c.offset[0]), int(c.offset[1])
		} else if n.read != nil {
			position = n.read()
		} else {
			position.x, position.y = s.integer(n.control, "get_h_scroll"), s.integer(n.control, "get_v_scroll")
		}
		if s.err != nil {
			return nil, s.err
		}
		next[n.key] = position
	}
	return next, nil
}

func (s *scene) mountScreenScroll(back, viewport, content nodeRef, r gfc.Rect, screen uint64, widget gfc.ScreenWidget) error {
	metrics, err := widget.NamedStyle.ScrollPanelMetrics()
	if err != nil {
		return err
	}
	if len(metrics.Inner) != 0 {
		if _, err = s.filePaint(back, r, metrics.Inner); err != nil {
			return fmt.Errorf("%s background: %w", widget.Name, err)
		}
	}
	panel, err := s.pixelScroll(viewport, content, widget.NamedStyle, metrics)
	if err != nil {
		return err
	}
	key := controlKey{screen, widget.Allocation()}
	p := s.tree.scrollPositions[key]
	p.name = widget.Name
	c := panel.client
	c.screen = s.tree
	c.offset = [2]int32{int32(p.x), int32(p.y)}
	s.tree.screenScrolls = append(s.tree.screenScrolls, panel)
	s.tree.scrollPositions[key] = p
	s.tree.scrolls = append(s.tree.scrolls, scrollNode{control: viewport, key: key, panel: c})
	return nil
}

func (s *scene) trackScroll(node nodeRef, screen uint64, v gfc.ScreenWidget, request uint64, offset int32) {
	key := controlKey{screen, v.Allocation()}
	p, ok := s.tree.scrollPositions[key]
	if !ok || p.request != request {
		p = scrollPosition{name: v.Name, request: request, y: int(offset)}
	}
	s.tree.scrollPositions[key] = p
	s.tree.scrolls = append(s.tree.scrolls, scrollNode{control: node, key: key})
	if p.x != 0 {
		s.set(node, "set_deferred", "scroll_horizontal", p.x)
	}
	if p.y != 0 {
		s.set(node, "set_deferred", "scroll_vertical", p.y)
	}
}
