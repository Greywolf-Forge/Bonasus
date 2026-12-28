package lsystem

import (
	"math"

	"bonasusx5/internal/pc24"
)

func narrowPC24Operand(v float64) bool {
	bits := math.Float64bits(v)
	magnitude := bits & 0x7fffffffffffffff
	if magnitude == 0 {
		return true
	}
	exponent := magnitude & 0x7ff0000000000000
	return exponent != 0 && exponent != 0x7ff0000000000000 && bits&((uint64(1)<<29)-1) == 0
}

func narrowPC24Result(a, b, value float64, product bool) (float64, bool) {
	if !narrowPC24Operand(a) || !narrowPC24Operand(b) {
		return 0, false
	}
	bits := math.Float64bits(value)
	magnitude := bits & 0x7fffffffffffffff
	if magnitude == 0 {
		if product && a != 0 && b != 0 || !product && a != -b {
			return 0, false
		}
		return value, true
	}
	exponent := magnitude & 0x7ff0000000000000
	if exponent == 0 || exponent == 0x7ff0000000000000 {
		return 0, false
	}
	return pc24.Round(value), true
}
