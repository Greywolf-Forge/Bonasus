//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

type CurrentVertexBinding struct {
	Usage, UsageIndex, ArraySlot uint32
}
