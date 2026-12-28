// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type MainCameraStartupCalls struct {
	Configuration                                     func() error
	Maximum                                           *float32
	StartDistance, Minimum, GlobeFirst                func() (float32, error)
	MaximumTurn, SpecialPitch, UpperPitch, LowerPitch func() (float32, error)
	MaximumYaw, MinimumYaw, FieldOfView               func() (float32, error)
	FieldOfViewOverride                               func() (int32, error)
	Pixels                                            func() (int32, int32, error)
	Correction                                        func() ([9]float32, error)
}

func (z *OrdinaryZoom) ConstructMainCamera(tree *nap.CurrentTree, calls MainCameraReceiverCalls) error {
	if z == nil || z.main != nil || z.look.constructed || z.lensBound {
		return mainCameraUnsupported("camera startup: main camera is already allocated")
	}
	return z.constructMainCameraReceiver(tree, calls, true)
}

func (c MainCameraStartupCalls) rebuild() cameraSourceRebuildCalls {
	minimum := func() (float32, error) { return cameraSourceReadFloat(c.Minimum, "camera startup: minimum distance") }
	return cameraSourceRebuildCalls{
		Maximum: c.Maximum, Minimum: minimum,
		Basis: func(in cameraSourceBasisOperands) ([9]float32, error) {
			return cameraSourceBasis(in, cameraSourceBasisCalls{
				GlobeFirst: c.GlobeFirst, Minimum: c.Minimum, MaximumTurn: c.MaximumTurn,
				SpecialPitch: c.SpecialPitch, UpperPitch: c.UpperPitch, LowerPitch: c.LowerPitch,
				MaximumYaw: c.MaximumYaw, MinimumYaw: c.MinimumYaw, CurrentCorrection: c.Correction,
			})
		},
		Frustum: func(bank *cameraSourceBank) error {
			return cameraSourceFrustum(bank, cameraSourceFrustumCalls{
				Maximum: c.Maximum, Pixels: c.Pixels, FieldOfView: c.FieldOfView,
				FieldOfViewOverride: c.FieldOfViewOverride, UpperPitch: c.UpperPitch,
				LowerPitch: c.LowerPitch, GlobeFirst: c.GlobeFirst, Minimum: c.Minimum,
			})
		},
	}
}

func (z *OrdinaryZoom) InitializeMainCamera(c MainCameraStartupCalls) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || m.initEntered || m.initialized {
		return m.fail(mainCameraUnsupported("camera startup: constructor must complete exactly once"))
	}
	m.initEntered = true
	if c.Configuration == nil {
		return m.fail(mainCameraUnsupported("camera startup: configuration is missing"))
	}
	if err = c.Configuration(); err != nil {
		return m.fail(err)
	}
	m.sourceChild = &cameraLookChild{enabled: 1, forced: 0}
	z.look.child = m.sourceChild
	z.current.Viewport = [4]float32{0, 1, 1, 0}
	z.current.Center = [2]float32{math.Float32frombits(0x3f000000), math.Float32frombits(0x3f11aaaa)}
	z.current.centerKnown = true
	start, err := cameraSourceReadFloat(c.StartDistance, "camera startup: starting distance")
	if err != nil {
		return m.fail(err)
	}
	if c.Maximum == nil {
		return m.fail(mainCameraUnsupported("camera startup: maximum distance query is missing"))
	}
	zoom, err := cameraSourceInverse(start, c.Maximum, func() (float32, error) {
		return cameraSourceReadFloat(c.Minimum, "camera frame completion: minimum distance")
	})
	if err != nil {
		return m.fail(err)
	}
	z.current.Zoom = float32(zoom)
	if err = z.current.rebuild(c.rebuild()); err != nil {
		return m.fail(err)
	}
	offset := float64(math.Float32frombits(0x49742400))
	z.current.Eye[0] = float32(pc24.Add(float64(z.current.Eye[0]), offset))
	z.current.Target[0] = float32(pc24.Add(float64(z.current.Target[0]), offset))
	z.desired.copyFrom(&z.current)
	z.saved.copyFrom(&z.desired)
	if err = z.applyMainCameraSource(&z.current); err != nil {
		return err
	}
	z.look.copyCurrent = true
	m.initialized = true
	return nil
}

func (z *OrdinaryZoom) MainCameraControlReady() error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	if !m.sourceBirth || !m.initialized || !m.applied {
		return mainCameraUnsupported("Land reached an incomplete physical Main birth")
	}
	return nil
}

func (z *OrdinaryZoom) legacyMainProjection() error {
	if z == nil {
		return mainCameraUnsupported("ordinary projection has no control owner")
	}
	if z.main == nil || !z.main.sourceBirth {
		return nil
	}
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	return m.fail(mainCameraUnsupported("camera startup: terrain is ready but the active camera has no target or restore handler"))
}
