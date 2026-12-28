// SPDX-License-Identifier: MIT
package presentation

type WorldLaunch struct {
	Player           int32
	Origin, Position [3]float32
	Elapsed          float32
	Generation       uint64
	File, Node       string
	Event            int32
	Tracks           []LaunchTrack
}

type LaunchTrack struct {
	Event              int32
	Priority           int32
	Project, Part, Art int32
}
