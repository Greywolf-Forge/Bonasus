//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

func MainCameraShakeEnvelope(time, frequency, amplitude float32) float32 {
	panic("Main shake x87 envelope requires the qualified amd64 backend")
}
