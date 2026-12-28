//go:build amd64

// SPDX-License-Identifier: MIT
package pc24

func D3DXMatrixMultiplySSE(out, left, right *[16]float32) {
	a, b := *left, *right
	var result [16]float32
	for row := range 4 {
		for column := range 4 {
			var p0, p1, p2, p3 float32
			if row == 3 {

				p0 = float32(b[column] * a[12])
				p1 = float32(b[4+column] * a[13])
				p2 = float32(b[8+column] * a[14])
				p3 = float32(b[12+column] * a[15])
			} else {
				p0 = float32(a[row*4] * b[column])
				p1 = float32(a[row*4+1] * b[4+column])
				p2 = float32(a[row*4+2] * b[8+column])
				p3 = float32(a[row*4+3] * b[12+column])
			}
			sum := float32(p0 + p1)
			if row == 0 || row == 3 {
				result[row*4+column] = float32(sum + float32(p2+p3))
			} else {
				result[row*4+column] = float32(float32(sum+p2) + p3)
			}
		}
	}
	*out = result
}
