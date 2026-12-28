//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (l *Land) currentContourBaseTarget() (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if l == nil || l.window == nil || l.units == nil || l.units.port == nil {
		return zero, errors.New("contour BASE has no live Land target")
	}
	return l.window.currentContourBaseTargetFor(l.units.port, l.units.sourceDisplayProfile)
}

func (w *Window) currentContourBaseTargetFor(parent nodeRef, profile sourceDisplayTargetProfile) (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if w == nil || parent == nil {
		return zero, errors.New("contour BASE has no live target")
	}
	access, err := w.drawAccess()
	if err != nil {
		return zero, err
	}
	return access.contourBaseTarget(parent, profile)
}

func (a drawAccess) contourBaseTarget(parent nodeRef, profile sourceDisplayTargetProfile) (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if parent == nil {
		return zero, errors.New("contour BASE has no live target")
	}
	actual, err := a.rendererIdentity()
	if err != nil {
		return zero, err
	}
	if actual.Backend == RendererCompatibility {
		return zero, currentOrdinaryEnvironmentBackend(actual)
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return zero, &nap.UnsupportedCurrent{Operation: "contour BASE requires actual GLES or Forward+ Vulkan"}
	}
	target, err := a.borrowSpatialTarget(parent)
	if err != nil {
		return zero, err
	}
	if target.profile != sourceDisplayMIXTypedADD || !target.domain || profile != target.profile {
		return zero, &nap.UnsupportedCurrent{Operation: "Forward contour BASE requires its existing profile3/UNORM8 target"}
	}

	return target, nil
}
