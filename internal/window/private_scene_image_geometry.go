//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

func (p *GeometryResidency) ApplyPrivateSceneImageCall(call PrivateSceneImageCall) (PrivateSceneImageReply, error) {
	if p == nil || call.pool != p {
		return PrivateSceneImageReply{}, errors.New("private image call belongs to another geometry residency owner")
	}

	return p.w.ApplyPrivateSceneImageCall(call)
}
