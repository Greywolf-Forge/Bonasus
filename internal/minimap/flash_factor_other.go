//go:build !amd64 || !cgo

package minimap

import "math"

func flashFactor(elapsed float32) float32 {

	weight := float32(math.Abs(math.Sin(float64(elapsed)*4))*.7) + .3
	return float32(float32(1-weight)*float32(.2)) + weight
}
