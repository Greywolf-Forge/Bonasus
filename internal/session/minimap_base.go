//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
)

func InitializeMinimapColor(p gamecore.Provider, child *minimap.Surface) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.dirtyEngine == nil {
		h.dirtyEngine = make(map[int32]bool)
	}
	h.dirtyEngine[2] = true
	if h.plots.fog != nil {
		if err := h.plots.fog.WriteCurrent(child.SetFog); err != nil {
			return err
		}
	}
	return UpdateMinimapColors(p)
}

func TakeFullMinimapDirty(p gamecore.Provider) (bool, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return false, e
	}
	if !h.plots.live || !h.dirtyEngine[2] {
		return false, nil
	}
	delete(h.dirtyEngine, 2)
	return true, nil
}
