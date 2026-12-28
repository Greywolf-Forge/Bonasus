//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

func waterOverlayPriority() int { return immediateWorldPriority(ordinaryWaterClass) + 1 }

func groundAnnotationPriority(priority int, projected bool) int {
	if projected {
		return max(priority, waterOverlayPriority())
	}
	return priority
}
