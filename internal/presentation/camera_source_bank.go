// SPDX-License-Identifier: MIT
package presentation

type cameraSourceBank struct {
	Eye                                     [3]float32
	Matrix                                  [9]float32
	Zoom, SmoothTurn, BaseTurn, BasePitch   float32
	Target                                  [3]float32
	Frustum                                 [6]float32
	Orthographic                            uint8
	FrustumPadding                          [3]byte
	Viewport                                [4]float32
	Center                                  [2]float32
	Flags                                   [4]uint8
	frustumKnown, centerKnown, paddingKnown bool
}

const (
	cameraSourceAutoTurn = iota
	cameraSourceSpecialPitch
	cameraSourceSkipCenter
	cameraSourceOrthographic
)

func newCameraSourceBank() cameraSourceBank {
	return cameraSourceBank{
		Eye:    [3]float32{0, 0, 0},
		Matrix: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1},
		Zoom:   0, SmoothTurn: 0, BaseTurn: 0, BasePitch: 0,
		Target:       [3]float32{0, 0, 0},
		Orthographic: 0,
		Viewport:     [4]float32{0, 0, 0, 0},
		Flags:        [4]uint8{1, 0, 0, 0},
		frustumKnown: false, centerKnown: false,
	}
}

func (bank *cameraSourceBank) copyFrom(source *cameraSourceBank) {
	*bank = *source
}
