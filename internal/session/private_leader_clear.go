//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (f *privateLeaderTargetConstruction) setLateClear() error {
	var err error
	if f.clearStarted {
		if f.pending == nil {
			return nil
		}
		resume, ok := f.pending.(interface{ Resume() error })
		if !ok {
			return f.stop(f.pending)
		}
		err = resume.Resume()
	} else {
		f.clearStarted = true
		f.clearTarget = f.owner.target
		if f.owner.withBackground {
			f.lateClear = [4]float32{1, 0, 0, 1}
		} else {
			f.lateClear = [4]float32{0, 0, 0, 0}
		}
		receiver, ok := f.owner.renderer.(presentation.PrivateSceneTargetClearSetter)
		if !ok {
			return f.block(&nap.UnsupportedCurrent{Operation: "leader view: final target clear is unavailable"})
		}
		err = receiver.SetPrivateSceneTargetClear(f.clearTarget, f.lateClear)
	}
	f.pending = err
	if err != nil {
		return f.stop(err)
	}
	return nil
}
