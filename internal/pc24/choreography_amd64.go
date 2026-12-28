//go:build amd64

// SPDX-License-Identifier: MIT
package pc24

func ExpSelectionWeight(draw float32, last uint32) float64

func SinThenCos(angle float64) (sin, cos float32)
func CosThenSin(angle float64) (sin, cos float32)

func HealthBillboardRadial(angle, radius float32) (x, y float32)
