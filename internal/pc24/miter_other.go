//go:build !amd64

package pc24

import "math"

func Miter(root, coefficient float64, x, y, amount float32) (float32, float32) {
	return float32(math.NaN()), float32(math.NaN())
}
