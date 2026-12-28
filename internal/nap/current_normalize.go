// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func NewCurrentNormalTable() (table [256]uint32) {
	for index := range 128 {
		for half, exponent := range []uint32{0x3f80, 0x4000} {
			input := math.Float32frombits((uint32(index) | exponent) << 16)
			root := float32(pc24.Sqrt(float64(input)))
			table[index+half*128] = math.Float32bits(root) & 0x7fffff
		}
	}
	return table
}

func CurrentNormalizeApprox(v [3]float32, table *[256]uint32) [3]float32 {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	squared := float32(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z)))
	return currentNormalizeApproxSquared(v, squared, table)
}

func currentNormalizeApproxSquared(v [3]float32, squared float32, table *[256]uint32) [3]float32 {
	word := math.Float32bits(squared)
	reciprocal := float64(0)
	if word != 0 {
		exponent := int32(word>>23) - 127
		mantissa := word & 0x7fffff
		if exponent&1 != 0 {
			mantissa |= 0x800000
		}
		root := uint32((exponent>>1)+127)<<23 | table[mantissa>>16]
		reciprocal = pc24.Div(1, float64(math.Float32frombits(root)))
	}
	for index := range v {
		v[index] = float32(pc24.Mul(float64(v[index]), reciprocal))
	}
	return v
}
