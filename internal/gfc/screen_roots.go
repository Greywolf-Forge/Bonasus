package gfc

import (
	"maps"
	"slices"
)

type ScreenRoot struct {
	Handle                        uint64
	Rect                          Rect
	Active, RootHidden, PassInput bool
}

func (f *Frame) AppendedScreen(previous *Frame) (Screen, bool) {
	next := f.addedScreen(previous)
	if next == nil || f.revision != previous.revision+1 {
		return Screen{}, false
	}
	for handle, old := range previous.screens {
		if f.screens[handle] != old {
			return Screen{}, false
		}
	}
	return *next.clone(), true
}

func (f *Frame) addedScreen(previous *Frame) *Screen {
	if !f.SameOwner(previous) || f.revision <= previous.revision ||
		len(f.screens) != len(previous.screens)+1 || len(f.screenOrder) != len(previous.screenOrder)+1 ||
		!slices.Equal(f.screenOrder[:len(previous.screenOrder)], previous.screenOrder) ||
		len(f.dialogs)+len(previous.dialogs) != 0 || !f.samePopupLayer(previous) ||
		f.activitySequence != previous.activitySequence || f.focusRevision != previous.focusRevision ||
		f.tabFocus != previous.tabFocus {
		return nil
	}
	id := f.screenOrder[len(previous.screenOrder)]
	next := f.screens[id]
	if next == nil || !next.Active || next.Focus != "" || next.Minimap.surface != nil || next.Ship != nil {
		return nil
	}
	for handle, old := range previous.screens {

		if handle >= id || old == nil || old.Active && old.Focus != "" {
			return nil
		}
	}
	return next
}

func (f *Frame) screenStack() []uint64 {
	keys := slices.Collect(maps.Keys(f.screens))
	slices.Sort(keys)
	for i, handle := range keys {
		if f.screens[handle].mainSlot {
			copy(keys[1:i+1], keys[:i])
			keys[0] = handle
			break
		}
	}
	return keys
}

func (f *Frame) ScreenRoots() []ScreenRoot {
	if f == nil {
		return nil
	}
	keys := f.screenStack()
	out := make([]ScreenRoot, 0, len(keys))
	for _, handle := range keys {
		s := f.screens[handle]
		out = append(out, ScreenRoot{Handle: handle, Rect: s.Rect,
			Active: s.Active, RootHidden: s.RootHidden, PassInput: s.PassInput})
	}
	return out
}
