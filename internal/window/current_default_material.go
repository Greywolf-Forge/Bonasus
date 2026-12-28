//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func currentDefaultMaterial(sh *nap.RestShape) bool {
	return sh != nil && sh.CurrentShader() == nil &&
		(sh.CurrentGeometryData() != nil || sh.Shader == "")
}
