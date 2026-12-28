// SPDX-License-Identifier: MIT
package platform

func Volumes() ([]Volume, error) {
	return []Volume{{Root: "/", Kind: VolumeLocal}}, nil
}
