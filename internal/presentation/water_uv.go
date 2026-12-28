// SPDX-License-Identifier: MIT
package presentation

type WaterUVObservation struct {
	UV     [2][2][4]uint32
	PlotUV [2][2][4]uint32
	Alpha  uint32
}
