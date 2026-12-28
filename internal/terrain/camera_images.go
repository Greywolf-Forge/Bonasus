package terrain

import (
	"errors"
	"image"

	"bonasusx5/internal/presentation"
)

type CameraImage struct {
	Slot  image.Point
	Frame presentation.WorldFrame
}

func (h *Relief) TargetCamera(frame presentation.WorldFrame) (presentation.WorldFrame, error) {
	if h == nil || h.recipe == nil {
		return frame, errors.New("camera focus requires landscape wrap geometry")
	}
	if !h.recipe.wrapX && !h.recipe.wrapY {
		return frame, nil
	}
	rect, err := h.cameraContour()
	if err != nil {
		return frame, err
	}
	eye := [2]float32{float32(frame.Eye[0]), float32(frame.Eye[1])}
	target := [2]float32{float32(frame.Target[0]), float32(frame.Target[1])}
	base, focus, err := cameraImageBase(rect, eye, target, h.recipe.wrapX, h.recipe.wrapY)
	if err != nil {
		return frame, err
	}
	for axis := range focus {
		if target[axis] != focus[axis] {
			if !finite(base[axis]) || !finite(focus[axis]) {
				return frame, errors.New("nonfinite landscape camera translation")
			}
			frame.Eye[axis], frame.Target[axis] = float64(base[axis]), float64(focus[axis])
		}
	}
	return frame, nil
}

func (h *Relief) CameraImages(frame presentation.WorldFrame, target [2]float32) ([]CameraImage, error) {
	if h.recipe == nil {
		return nil, errors.New("ordinary camera requires landscape wrap geometry")
	}

	if !h.recipe.wrapX && !h.recipe.wrapY {
		return []CameraImage{{Frame: frame}}, nil
	}
	return h.CameraImagesWithQueries(frame, target, func(axis int) (bool, error) {
		if axis == 0 {
			return h.recipe.wrapX, nil
		}
		return h.recipe.wrapY, nil
	})
}

func (h *Relief) contourSpan() [2]float32 {
	spacing := h.size / 16
	return [2]float32{float32(float32(h.stride-1)*spacing) - h.size, float32(float32(h.rows-1)*spacing) - h.size}
}
