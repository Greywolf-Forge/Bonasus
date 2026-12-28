// SPDX-License-Identifier: MIT
package terrain

func (h *Relief) CameraFitContour() ([4]float32, error) {
	return h.cameraContour()
}
