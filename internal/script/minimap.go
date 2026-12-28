//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/session"
	"errors"
)

func (r *Runtime) UpdateMainMinimapSection() error {
	if e := r.ready(); e != nil {
		return e
	}
	if r.tabs == nil {
		return nil
	}
	dirty, err := session.MinimapSectionDirty(r.provider)
	if err != nil || !dirty {
		return err
	}
	if r.uiActive {
		return errors.New("ordinary minimap update called inside a script transaction")
	}
	applied := false
	err = r.uiCall(func() error {
		id := r.tabs.MainMinimapHandle()
		if id == 0 {
			return nil
		}
		shown, e := r.minimapShown()
		if e != nil || !shown {
			return e
		}
		center, e := session.MinimapCenter(r.provider)
		if e != nil {
			return e
		}
		if _, e = r.tabs.ScreenCall(id, "updateMinimapSection", []any{center, true}); e != nil {
			return e
		}
		applied = true
		return nil
	})
	if err != nil || !applied {
		return err
	}
	return session.ConsumeMinimapSectionDirty(r.provider)
}
func (r *Runtime) minimapShown() (bool, error) {
	mode, e := session.ShowInterface(r.provider)
	return mode == session.InterfaceShow || mode == session.InterfaceMinimapOnly || mode == session.InterfaceAdvancedStart, e
}
func (r *Runtime) minimapSection(m gfc.Minimap, whole, outside bool) (minimap.Section, error) {
	if m.Grid().X == 0 {
		return minimap.Section{}, nil
	}
	if m.External {
		return m.ArchiveSection(whole, outside)
	}
	return session.MinimapSection(r.provider, m.Grid(), m.Bounds, m.Override, whole, outside)
}
