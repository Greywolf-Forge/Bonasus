// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/fxscan"

func bindCurrentUnitInverseViewMatrix(receiver currentUnitMatrixSetter, parameter int, matrix [16]uint32,
	table *fxscan.D3D9ConstantTable, scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	return bindCurrentUnitMatrix(receiver, parameter, matrix, table, 64, 3, scratch, upload)
}
