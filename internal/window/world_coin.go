//go:build libgodot && linux && amd64 && cgo

package window

type CoinReport struct {
	KFM, NIF string
	Layers   []uint16
	Shapes   int
}
