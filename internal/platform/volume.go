// SPDX-License-Identifier: MIT
package platform

type Volume struct {
	Root string
	Kind VolumeKind
}

type VolumeKind uint8

const (
	VolumeLocal VolumeKind = iota
	VolumeRemovable
	VolumeNetwork
	VolumeOptical
)
