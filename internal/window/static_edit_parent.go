//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
)

type screenAttachmentReflow struct {
	screen uint64
	boxes  []*screenAttachmentBox
	rects  map[uint64]gfc.Rect
}

func (b *screenAttachmentReflow) apply(s *scene) error {
	var current *gfc.Screen
	for _, scr := range s.tree.frame.Screens() {
		if scr.Handle() == b.screen {
			copy := scr
			current = &copy
			break
		}
	}
	if current == nil {
		return fmt.Errorf("retained StaticEdit parent screen retired")
	}
	plan, err := s.attachedPanelPlacements(*current)
	if err != nil {
		return err
	}

	for _, box := range b.boxes {
		for _, old := range box.entries {
			id := old.widget.Allocation()
			next, ok := plan[id]
			if !ok {
				return fmt.Errorf("retained attachment allocation %d missing", id)
			}
			before := b.rects[id]
			if old.widget.Kind != "MultilineText" && (before.Width != next.rect.Width || before.Height != next.rect.Height) {
				return fmt.Errorf("StaticEdit nonclient requires unqualified retained %s resize", old.widget.Kind)
			}
		}
	}
	for _, box := range b.boxes {
		for i, old := range box.entries {
			next := plan[old.widget.Allocation()]
			entry := next.entry
			entry.node, entry.content = old.node, old.content
			box.entries[i] = entry
		}
	}
	for _, box := range b.boxes {
		box.layout(s, b.screen, nil, false)
		if s.err != nil {
			return s.err
		}
		for _, entry := range box.entries {
			b.rects[entry.widget.Allocation()] = plan[entry.widget.Allocation()].rect
		}
	}
	for _, edit := range s.tree.staticEdits {
		if edit.key.screen != b.screen || !edit.widget.AutoPlaced {
			continue
		}
		if next, ok := plan[edit.key.allocation]; ok {
			edit.resize(next.rect)

			edit.placeText(s)
			edit.syncBars(s)
		}
	}
	return s.err
}
