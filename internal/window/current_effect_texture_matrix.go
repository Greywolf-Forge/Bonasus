// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
)

func currentEffectTextureMatrix4(matrix *nap.NIFMatrix3Raw) (words [16]uint32) {
	if matrix == nil {
		words[0], words[5], words[10], words[15] = 0x3f800000, 0x3f800000, 0x3f800000, 0x3f800000
		return words
	}
	words[0] = math.Float32bits(matrix[0])
	words[4] = math.Float32bits(matrix[1])
	words[12] = math.Float32bits(matrix[2])
	words[1] = math.Float32bits(matrix[3])
	words[5] = math.Float32bits(matrix[4])
	words[13] = math.Float32bits(matrix[5])
	return words
}
