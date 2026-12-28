// SPDX-License-Identifier: MIT
package platform

import (
	"fmt"
	"unsafe"
)

var (
	getLogicalDrives = kernel.NewProc("GetLogicalDrives")
	getDriveType     = kernel.NewProc("GetDriveTypeW")
)

func Volumes() ([]Volume, error) {
	mask, _, err := getLogicalDrives.Call()
	if mask == 0 {
		return nil, fmt.Errorf("GetLogicalDrives: %w", err)
	}
	var volumes []Volume
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := [4]uint16{'A' + uint16(i), ':', '\\', 0}
		drive, _, _ := getDriveType.Call(uintptr(unsafe.Pointer(&root[0])))
		v := Volume{Root: string(rune(root[0])) + ":\\"}
		switch drive {
		case 0, 1:
			continue
		case 2:
			v.Kind = VolumeRemovable
		case 3, 6:
			v.Kind = VolumeLocal
		case 4:
			v.Kind = VolumeNetwork
		case 5:
			v.Kind = VolumeOptical
		default:
			return nil, fmt.Errorf("GetDriveTypeW(%s) returned %d", v.Root, drive)
		}
		volumes = append(volumes, v)
	}
	return volumes, nil
}
