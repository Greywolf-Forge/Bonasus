// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type MainCameraReceiverCalls struct {
	Register      func(nap.CurrentAVReference, func() error) error
	Unregister    func(nap.CurrentAVReference) error
	ReloadEnabled func() (bool, error)
	Reload        func(*OrdinaryZoom) error
}

type MainCameraApplySource struct {
	Eye          [3]float32
	Matrix       [9]float32
	Frustum      [6]float32
	Orthographic uint8
	Viewport     [4]float32
	FrustumKnown bool
}

type mainCameraReceiver struct {
	owner                    *OrdinaryZoom
	camera                   nap.CurrentCameraReference
	calls                    MainCameraReceiverCalls
	failure                  error
	applied                  bool
	retiring                 bool
	retired                  bool
	terminal                 uint8
	sourceBirth              bool
	initEntered, initialized bool
	sourceChild              *cameraLookChild
	sourceByte125            uint8
	sourceByte126            uint8
	sourceMode128            uint32
	sourceByte131            uint8
	sourceByte134            uint8
	sourceByte134Known       bool
	forcedCameraMaximum      bool
	sourceShakeTime          float32
	sourceShakeAmplitude     float32
	sourceShakeFrequency     float32
}

const (
	mainCameraUnregister uint8 = iota
	mainCameraDeleteChild
	mainCameraDeleteBase
	mainCameraRetired
)

func mainCameraUnsupported(operation string) error {
	return &nap.UnsupportedCurrent{Operation: operation}
}

func (m *mainCameraReceiver) fail(err error) error {
	if m.failure == nil {
		m.failure = err
	}
	return err
}

func (z *OrdinaryZoom) ConstructMainCameraReceiver(tree *nap.CurrentTree, calls MainCameraReceiverCalls) error {
	return z.constructMainCameraReceiver(tree, calls, false)
}

func (z *OrdinaryZoom) constructMainCameraReceiver(tree *nap.CurrentTree, calls MainCameraReceiverCalls, sourceBirth bool) error {
	if z == nil || z.main != nil {
		return mainCameraUnsupported("Main receiver requires its unbound OrdinaryZoom owner")
	}

	if calls.Register == nil || calls.Unregister == nil {
		return mainCameraUnsupported("Main receiver requires its actual reload registry lifetime")
	}
	camera, err := tree.NewCamera()
	if err != nil {
		return err
	}
	m := &mainCameraReceiver{owner: z, camera: camera, calls: calls, sourceBirth: sourceBirth}
	z.main = m
	if sourceBirth {
		m.sourceByte125 = 0
		m.sourceByte126 = 0
		m.sourceMode128 = 0
		m.sourceByte131 = 0

		z.look = cameraLookControl{constructed: true, copyCurrent: true, mouseFlying: true}
		z.current = newCameraSourceBank()
		z.desired = newCameraSourceBank()
		z.saved = newCameraSourceBank()
		m.sourceShakeTime = 0
	}
	if err := calls.Register(camera.AVReference(), func() error { return z.reloadMainCamera() }); err != nil {
		return m.fail(err)
	}
	return nil
}

func (z *OrdinaryZoom) mainCameraLive() (*mainCameraReceiver, error) {
	if z == nil || z.main == nil || z.main.owner != z {
		return nil, mainCameraUnsupported("Main receiver has no matching OrdinaryZoom owner")
	}
	m := z.main
	if m.retiring || m.retired {
		return nil, mainCameraUnsupported("Main receiver is in its direct terminal")
	}
	if m.failure != nil {
		return nil, m.failure
	}
	return m, nil
}

func (z *OrdinaryZoom) reloadMainCamera() error {
	if z == nil || z.main == nil || z.main.owner != z {
		return mainCameraUnsupported("camera reload: main camera was never registered")
	}
	m := z.main
	if m.calls.ReloadEnabled == nil {
		return m.fail(mainCameraUnsupported("camera reload: terrain is unavailable"))
	}
	enabled, err := m.calls.ReloadEnabled()
	if err != nil {
		return m.fail(err)
	}
	if !enabled {
		return nil
	}
	if _, err := z.mainCameraLive(); err != nil {
		return err
	}
	if m.calls.Reload == nil {
		return m.fail(mainCameraUnsupported("camera reload: reload callback is missing"))
	}
	if err := m.calls.Reload(z); err != nil {
		return m.fail(err)
	}
	return nil
}

func (z *OrdinaryZoom) ApplyMainCamera(source MainCameraApplySource) error {
	m, err := z.mainCameraLive()
	if err != nil {
		return err
	}
	m.applied = false
	if err := m.camera.SetLocal(source.Eye, source.Matrix); err != nil {
		return m.fail(err)
	}
	if !source.FrustumKnown {
		return m.fail(mainCameraUnsupported("camera reload: current frustum is uninitialized"))
	}
	if err := m.camera.SetFrustum(source.Frustum, source.Orthographic != 0); err != nil {
		return m.fail(err)
	}
	if err := m.camera.SetViewport(source.Viewport); err != nil {
		return m.fail(err)
	}
	if err := m.camera.Update(0, true); err != nil {
		return m.fail(err)
	}
	m.applied = true
	return nil
}

func (z *OrdinaryZoom) applyMainCameraSource(bank *cameraSourceBank) error {
	if bank == nil {
		return mainCameraUnsupported("camera reload: current camera state is unavailable")
	}
	return z.ApplyMainCamera(MainCameraApplySource{
		Eye: bank.Eye, Matrix: bank.Matrix,
		Frustum: bank.Frustum, Orthographic: bank.Orthographic,
		Viewport: bank.Viewport, FrustumKnown: bank.frustumKnown,
	})
}

func (z *OrdinaryZoom) AppliedMainCamera() (nap.CurrentCameraReference, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return nap.CurrentCameraReference{}, err
	}
	if !m.applied {
		return nap.CurrentCameraReference{}, mainCameraUnsupported("Main receiver has no completed physical apply")
	}
	if _, err := m.camera.State(); err != nil {
		return nap.CurrentCameraReference{}, err
	}
	return m.camera, nil
}

func (z *OrdinaryZoom) MainCameraFailure() error {
	if z == nil || z.main == nil {
		return nil
	}
	return z.main.failure
}

func (z *OrdinaryZoom) RetireMainCamera() error {
	if z == nil || z.main == nil || z.main.owner != z {
		return mainCameraUnsupported("Main direct terminal has no matching owner")
	}
	m := z.main
	if m.retired {
		return nil
	}
	m.retiring, m.applied = true, false
	for {
		switch m.terminal {
		case mainCameraUnregister:
			if err := m.calls.Unregister(m.camera.AVReference()); err != nil {
				return m.fail(err)
			}
			m.terminal = mainCameraDeleteChild
		case mainCameraDeleteChild:
			if m.sourceBirth {
				if z.look.child != m.sourceChild {
					return m.fail(mainCameraUnsupported("Main terminal lost its constructed child+138"))
				}

				z.look.child, m.sourceChild = nil, nil
			}
			m.terminal = mainCameraDeleteBase
		case mainCameraDeleteBase:
			if err := m.camera.AVReference().DeleteUnowned(); err != nil {
				return m.fail(err)
			}
			m.terminal = mainCameraRetired
		case mainCameraRetired:
			m.retired = true
			return nil
		default:
			return m.fail(mainCameraUnsupported("Main direct terminal has an invalid cursor"))
		}
	}
}
