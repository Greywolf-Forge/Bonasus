//go:build bts319 && linux && amd64 && cgo

package session

import "bonasusx5/internal/gamecore"

func DirtyScreenControls(p gamecore.Provider) error {
	err := Check(p)
	if err != nil {
		return err
	}
	h := activeClient.Load().host
	h.setDirty(6, true)
	h.setDirty(7, true)
	return nil
}
