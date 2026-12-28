// SPDX-License-Identifier: MIT
package pc24

func GlobeChordRadius(angle, spacing float32, aspect float64) float32

func GlobeSineRowSum(count uint32, angle float32) float64 {
	if angle == 0 {
		return 0
	}
	return globeSineRowSum(count, angle)
}
func globeSineRowSum(count uint32, angle float32) float64
