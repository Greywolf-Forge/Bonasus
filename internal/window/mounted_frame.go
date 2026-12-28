//go:build libgodot && linux && amd64 && cgo

package window

import "bonasusx5/internal/gfc"

func (t *DialogTree) MountsFrame(f *gfc.Frame) bool {
	return f != nil && t.alive() && t.window.gui == t && t.frame == f
}
