// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type sceneManager struct {
	camera00     nap.CurrentAVSlot
	root04       nap.CurrentAVSlot
	raw08To1C    [6]any
	names20      *sceneNameTable
	list24       sceneManagerList
	list34       sceneManagerList
	word44       uint32
	raw48, raw4C any
	alpha50      nap.CurrentAlphaAccumulatorSlot

	process                  *ffontProcess
	rootFields               *ffontCompanionBase
	cameraFields             *sceneCamera
	alphaFields              *sceneAlphaAccumulator
	initEntered, initialized bool
	initPhase                string
	initStopped              error
	closeCall                *sceneManagerCloseCall
	destroyed                bool
}

func newSceneManager(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource) (*sceneManager, error) {
	m := &sceneManager{}
	return m, m.initialize(tree, process, renderer)
}

func (m *sceneManager) stopInitialize(err error) error {
	m.initStopped = fmt.Errorf("scene manager %s: %w", m.initPhase, err)
	return m.initStopped
}

func (m *sceneManager) initialize(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource) error {
	if m == nil {
		return errors.New("scene manager constructor has no receiver")
	}
	if m.initEntered {
		if m.initStopped != nil {
			return m.initStopped
		}
		return errors.New("scene manager constructor was already entered")
	}
	if tree == nil || process == nil || process.issuer == nil {
		return errors.New("scene manager constructor has no actual tree/process binding")
	}
	if err := tree.RequireProcess(process.issuer); err != nil {
		return err
	}
	m.initEntered = true
	m.process = process
	m.camera00 = nap.CurrentAVSlot{}
	m.root04 = nap.CurrentAVSlot{}
	m.list24.initialize(sceneManagerList24)
	m.list34.initialize(sceneManagerList34)
	m.alpha50 = nap.CurrentAlphaAccumulatorSlot{}
	m.raw08To1C = [6]any{}
	frustum := [6]float32{-512, 512, 384, -384, 512, 1536}

	m.initPhase = "initialize full-screen root"
	var err error
	m.rootFields, err = newSceneManagerRoot(tree, process, renderer)
	if err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "M04 owning assignment"
	if err := m.root04.Set(m.rootFields.av); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "fresh M04 vAC position"
	if err := storeFFontCompanionPosition(m.root04.Borrow(), [3]float32{-512, -384, 0}); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "fresh M04 full Update0"
	if err := m.root04.Borrow().Update(0, true); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "create scene camera"
	m.cameraFields, err = newSceneCamera(tree, 45)
	if err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "M00 owning assignment"
	if err := m.camera00.Set(m.cameraFields.camera.AVReference()); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "fresh M00 first derived Update0"
	camera, err := m.borrowSceneCamera()
	if err != nil {
		return m.stopInitialize(err)
	}
	if err := camera.update(0); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "fresh M00 orthographic frustum"
	camera, err = m.borrowSceneCamera()
	if err != nil {
		return m.stopInitialize(err)
	}
	if err := camera.camera.SetFrustum(frustum, true); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "fresh M00 raw Local translation"
	av := m.camera00.Borrow()
	for component, value := range [3]float32{0, -1024, 0} {
		if err := av.StoreMeshUpdateLocalTranslation(component, value); err != nil {
			return m.stopInitialize(err)
		}
	}
	m.initPhase = "fresh M00 second derived Update0"
	camera, err = m.borrowSceneCamera()
	if err != nil {
		return m.stopInitialize(err)
	}
	if err := camera.update(0); err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "M20 named table 37/1"
	m.names20 = newSceneManagerNameTable()
	m.word44 = 0
	m.raw48 = nil
	m.raw4C = nil

	m.process.sceneGlobals[0] = 0
	m.process.sceneGlobalsKnown[0] = true
	m.process.sceneGlobals[2] = 0
	m.process.sceneGlobalsKnown[2] = true
	m.process.sceneGlobals[1] = 0
	m.process.sceneGlobalsKnown[1] = true
	m.process.sceneGlobals[3] = 0
	m.process.sceneGlobalsKnown[3] = true

	m.initPhase = "create alpha accumulator"
	m.alphaFields, err = newSceneAlphaAccumulator(process.issuer)
	if err != nil {
		return m.stopInitialize(err)
	}
	m.initPhase = "M50 owning assignment"
	if err := m.alpha50.Set(m.alphaFields.reference); err != nil {
		return m.stopInitialize(err)
	}
	m.initialized = true
	m.initPhase = "constructor returned"
	return nil
}

func (m *sceneManager) borrowSceneCamera() (*sceneCamera, error) {
	ref := m.camera00.Borrow()
	if ref.IsNull() || m.cameraFields == nil || ref != m.cameraFields.camera.AVReference() {
		return nil, errors.New("scene manager M00 has no matching physical scene-camera fields")
	}
	return m.cameraFields, nil
}

type sceneManagerCloseCall struct {
	phase           uint8
	table           *sceneNameTable
	aux48           any
	auxEntered      bool
	auxStopped      error
	automaticRoot   ffontAVTemporary
	automaticCamera ffontAVTemporary
	running         bool
}

func (m *sceneManager) destroy() error {
	if m == nil || !m.initialized {
		return errors.New("scene manager terminal has no normally constructed receiver")
	}
	if m.closeCall == nil {
		m.closeCall = &sceneManagerCloseCall{}
	}
	c := m.closeCall
	if c.running {
		return errors.New("scene manager terminal reentered its retained invocation")
	}
	c.running = true
	defer func() { c.running = false }()
	for {
		switch c.phase {
		case 0:
			c.table = m.names20
			c.phase = 1
		case 1:
			if c.table != nil {
				if err := c.table.destroy(); err != nil {
					return err
				}
				m.names20 = nil
			}
			c.phase = 2
		case 2:
			if err := m.root04.Clear(); err != nil {
				return err
			}
			c.phase = 3
		case 3:
			if err := m.camera00.Clear(); err != nil {
				return err
			}
			c.phase = 4
		case 4:
			if err := m.alpha50.Clear(); err != nil {
				return err
			}
			c.phase = 5
		case 5:

			if !c.auxEntered {
				c.aux48 = m.raw48
				c.auxEntered = true
			}
			if c.aux48 != nil {
				if c.auxStopped == nil {
					c.auxStopped = errors.New("scene manager clear reached an unbound non-NULL M48 owner")
				}
				return c.auxStopped
			}
			c.phase = 6
		case 6:

			if err := m.alpha50.Release(); err != nil {
				return err
			}
			c.phase = 7
		case 7:
			if err := m.list34.destroy(); err != nil {
				return err
			}
			c.phase = 8
		case 8:
			if err := m.list24.destroy(); err != nil {
				return err
			}
			c.phase = 9
		case 9:
			c.automaticRoot.value = m.root04.Borrow()
			c.phase = 10
		case 10:

			if err := c.automaticRoot.release(); err != nil {
				return err
			}
			c.phase = 11
		case 11:
			c.automaticCamera.value = m.camera00.Borrow()
			c.phase = 12
		case 12:
			if err := c.automaticCamera.release(); err != nil {
				return err
			}
			c.phase = 13
		case 13:
			m.destroyed = true
			return nil
		}
	}
}
