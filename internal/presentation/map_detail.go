// SPDX-License-Identifier: MIT
package presentation

type MapDetail uint32

const (
	DetailInitial    MapDetail = 0
	DetailClose      MapDetail = 1
	DetailNormal     MapDetail = 2
	DetailTransition MapDetail = 4
	DetailGlobe      MapDetail = 8
)

func (d MapDetail) DrawsSpatial() bool {
	return d == DetailInitial || d == DetailClose || d == DetailNormal || d == DetailTransition
}

func (d MapDetail) DrawsGlobe() bool {
	return d == DetailTransition || d == DetailGlobe
}

func (d MapDetail) ShowsGroundSelection() bool {
	return d.DrawsSpatial() && d != DetailClose
}
