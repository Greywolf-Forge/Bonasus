//go:build libgodot && linux && amd64 && cgo

package window

import "embed"

//go:embed *.inc
var _ embed.FS
