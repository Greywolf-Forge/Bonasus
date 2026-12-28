// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type cameraSourceFrustumCalls struct {
	Maximum                                     *float32
	Pixels                                      func() (int32, int32, error)
	FieldOfView                                 func() (float32, error)
	FieldOfViewOverride                         func() (int32, error)
	UpperPitch, LowerPitch, GlobeFirst, Minimum func() (float32, error)
}

func cameraSourceFrustum(bank *cameraSourceBank, c cameraSourceFrustumCalls) error {

	if !bank.centerKnown {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: frustum center is uninitialized"}
	}
	center := bank.Center
	orthoFlag, skipCenter := bank.Flags[cameraSourceOrthographic], bank.Flags[cameraSourceSkipCenter]
	dx := pc24.Sub(float64(bank.Eye[0]), float64(bank.Target[0]))
	dy := pc24.Sub(float64(bank.Eye[1]), float64(bank.Target[1]))
	dz := pc24.Sub(float64(bank.Eye[2]), float64(bank.Target[2]))
	distance := float32(pc24.Sqrt(pc24.Add(
		pc24.Add(pc24.Mul(dz, dz), pc24.Mul(dx, dx)), pc24.Mul(dy, dy),
	)))

	spanX := pc24.Sub(float64(bank.Viewport[1]), float64(bank.Viewport[0]))
	if c.Pixels == nil {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: viewport size is unavailable"}
	}
	width, height, err := c.Pixels()
	if err != nil {
		return err
	}
	scaledX := pc24.MulWide(spanX, float64(width))
	spanY := pc24.Sub(float64(bank.Viewport[2]), float64(bank.Viewport[3]))
	scaledY := pc24.MulWide(spanY, float64(height))
	aspect := float32(pc24.Div(scaledX, scaledY))
	if c.Maximum == nil {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: maximum distance is unavailable"}
	}
	far := float32(pc24.Mul(float64(*c.Maximum), 5))
	fov, err := cameraSourceReadFloat(c.FieldOfView, "camera frustum: read FIELD_OF_VIEW")
	if err != nil {
		return err
	}
	if c.FieldOfViewOverride == nil {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: field of view settings are unavailable"}
	}
	override, err := c.FieldOfViewOverride()
	if err != nil {
		return err
	}
	if override > 0 {
		fov = float32(override)
	}

	halfAngle := pc24.MulWide(pc24.Mul(float64(fov), .5), math.Float64frombits(0x3f91df46a2529d39))
	if math.IsNaN(halfAngle) || math.IsInf(halfAngle, 0) || math.Abs(halfAngle) >= 0x1p63 ||
		math.IsNaN(float64(aspect)) || math.IsInf(float64(aspect), 0) {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: invalid tangent operands"}
	}
	halfX, halfY := pc24.DiagonalLensExtents(fov, aspect)
	planes := [6]float32{-halfX, halfX, halfY, -halfY, 10, far}
	orthographic := uint8(0)
	if orthoFlag != 0 {
		for i := 0; i < 4; i++ {
			planes[i] = float32(pc24.Mul(float64(planes[i]), float64(distance)))
		}
		orthographic = 1
	}

	if skipCenter == 0 {
		if _, err := cameraSourceReadFloat(c.UpperPitch, "camera frustum: read upper pitch"); err != nil {
			return err
		}
		if _, err := cameraSourceReadFloat(c.LowerPitch, "camera frustum: read lower pitch"); err != nil {
			return err
		}
		first, err := cameraSourceReadFloat(c.GlobeFirst, "camera frustum: globe threshold")
		if err != nil {
			return err
		}
		minimum, err := cameraSourceReadFloat(c.Minimum, "camera frustum: minimum distance")
		if err != nil {
			return err
		}
		width := pc24.Sub(float64(first), float64(minimum))
		fraction := float64(0)
		if width != 0 || distance != first {
			fraction = pc24.Div(pc24.Sub(float64(distance), float64(minimum)), width)
		}
		stored := float32(fraction)
		if fraction < 0 {
			stored = 0
		} else if fraction > 1 {
			stored = 1
		}
		power, err := cameraSourcePower(pc24.Sub(1, float64(stored)), 1)
		if err != nil {
			return err
		}
		shift := float64(math.Float32frombits(0x3df5c28f))
		center[1] = float32(pc24.Add(pc24.MulWide(power, shift), float64(center[1])))
	}

	centerX := pc24.Sub(float64(center[0]), .5)
	centerY := pc24.Sub(float64(center[1]), .5)
	horizontalSpan := pc24.Sub(float64(planes[1]), float64(planes[0]))
	verticalSpan := float32(pc24.Sub(float64(planes[2]), float64(planes[3])))
	offsetX := pc24.Mul(horizontalSpan, centerX)
	planes[1] = float32(pc24.Sub(float64(planes[1]), offsetX))
	planes[0] = float32(pc24.Sub(float64(planes[0]), offsetX))
	offsetY := pc24.Mul(float64(verticalSpan), centerY)
	planes[2] = float32(pc24.Sub(float64(planes[2]), offsetY))
	planes[3] = float32(pc24.Sub(float64(planes[3]), offsetY))

	bank.Frustum, bank.Orthographic = planes, orthographic
	bank.frustumKnown = true
	bank.paddingKnown = false
	return nil
}
