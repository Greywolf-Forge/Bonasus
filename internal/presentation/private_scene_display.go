// SPDX-License-Identifier: MIT
package presentation

import "errors"

type PrivateSceneImageDisplay struct {
	known       bool
	crop        [4]int32
	destination [2]int32
}

func NewPrivateSceneImageDisplay(source, destination [2]int32) PrivateSceneImageDisplay {
	return PrivateSceneImageDisplay{known: true,
		crop: [4]int32{0, 0, source[0] - 1, source[1] - 1}, destination: destination}
}

func (d PrivateSceneImageDisplay) Layout() (crop [4]int32, destination [2]int32, err error) {
	if !d.known {
		return crop, destination, errors.New("private scene image display source was not captured")
	}
	return d.crop, d.destination, nil
}

func (d PrivateSceneImageDisplay) AcceptsImage(width, height uint32) (bool, error) {
	if !d.known {
		return false, errors.New("private scene image display source was not captured")
	}
	return int32(width-1) >= d.crop[2] && int32(height-1) >= d.crop[3] &&
		d.crop[0] >= 0 && d.crop[1] >= 0, nil
}
