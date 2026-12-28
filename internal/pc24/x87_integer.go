// SPDX-License-Identifier: MIT
package pc24

import "math"

func TruncateInt32(value float64) int32 {
	value = math.Trunc(value)
	if math.IsNaN(value) || value < -2147483648 || value >= 2147483648 {
		return -2147483648
	}
	return int32(value)
}
