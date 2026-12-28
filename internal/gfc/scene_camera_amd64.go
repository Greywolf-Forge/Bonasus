// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type sceneCamera struct {
	camera      nap.CurrentCameraReference
	motion      [4]sceneCameraMotionAxis
	basis144    [9]float32
	initEntered bool
	initialized bool
	initPhase   string
	initStopped error
	updateCall  *sceneCameraUpdateCall
}

type sceneCameraMotionAxis struct {
	remaining float32
	rate      float32
}

func newSceneCamera(tree *nap.CurrentTree, diagonalDegrees float32) (*sceneCamera, error) {
	c := &sceneCamera{}
	return c, c.initialize(tree, diagonalDegrees)
}

func (c *sceneCamera) stopInitialize(err error) error {
	c.initStopped = fmt.Errorf("scene camera %s: %w", c.initPhase, err)
	return c.initStopped
}

func (c *sceneCamera) initialize(tree *nap.CurrentTree, diagonalDegrees float32) error {
	if c == nil {
		return errors.New("scene camera constructor has no receiver")
	}
	if c.initEntered {
		if c.initStopped != nil {
			return c.initStopped
		}
		return errors.New("scene camera constructor was already entered")
	}
	c.initEntered = true
	c.initPhase = "initialize scene camera"
	var err error
	c.camera, err = tree.NewCamera()
	if err != nil {
		return c.stopInitialize(err)
	}
	c.motion = [4]sceneCameraMotionAxis{}
	c.initPhase = "set diagonal field of view"
	if err := setSceneCameraFieldOfView(c.camera, diagonalDegrees, math.Float32frombits(0x3faaaaab)); err != nil {
		return c.stopInitialize(err)
	}
	c.initPhase = "set initial clipping distances"
	if err := setSceneCameraClipDistances(c.camera, 1, 10000); err != nil {
		return c.stopInitialize(err)
	}
	c.initPhase = "raw Camera110 viewport"
	if err := c.camera.SetViewport([4]float32{0, 1, 1, 0}); err != nil {
		return c.stopInitialize(err)
	}
	c.initPhase = "current process basis20/2C/14"
	basis, err := tree.ReadCurrentProcessBasis()
	if err != nil {
		return c.stopInitialize(err)
	}

	c.basis144 = [9]float32{
		basis.Y.X, basis.Z.X, basis.X.X,
		basis.Y.Y, basis.Z.Y, basis.X.Y,
		basis.Y.Z, basis.Z.Z, basis.X.Z,
	}
	c.initPhase = "raw same Camera Local rotation"
	if err := c.camera.AVReference().StoreMeshUpdateLocalRotation(c.basis144); err != nil {
		return c.stopInitialize(err)
	}

	c.initPhase = "constructor returned"
	c.initialized = true
	return nil
}

type sceneCameraUpdateCall struct {
	elapsed           float32
	axis              int
	stepped, prepared bool
	step              float32
	rotation          [9]float32
	translation       [3]float32
	translationStore  int
	finalPending      error
	running           bool
}

func (c *sceneCamera) update(elapsed float32) error {
	if c == nil || !c.initialized {
		return errors.New("scene camera update has no completed constructor")
	}
	if c.updateCall == nil {
		c.updateCall = &sceneCameraUpdateCall{elapsed: elapsed}
	}
	f := c.updateCall
	if math.Float32bits(f.elapsed) != math.Float32bits(elapsed) {
		return errors.New("scene camera update has a different unfinished time operand")
	}
	if f.running {
		return errors.New("scene camera update reentered its retained caller")
	}
	f.running = true
	defer func() { f.running = false }()
	for f.axis < len(c.motion) {
		axis := &c.motion[f.axis]
		if !f.stepped {

			if axis.remaining == 0 {
				f.axis++
				continue
			}
			remaining, step := pc24.SceneCameraMotionStep(axis.remaining, f.elapsed, axis.rate)
			axis.remaining = remaining
			f.step = step
			f.stepped = true
		}
		if !f.prepared {
			if err := f.prepare(c.camera); err != nil {
				return err
			}
			f.prepared = true
		}
		av := c.camera.AVReference()
		if f.axis < 3 {
			if err := av.StoreMeshUpdateLocalRotation(f.rotation); err != nil {
				return err
			}
		} else {
			for f.translationStore < len(f.translation) {
				if err := av.StoreMeshUpdateLocalTranslation(f.translationStore, f.translation[f.translationStore]); err != nil {
					return err
				}
				f.translationStore++
			}
		}
		f.axis++
		f.stepped, f.prepared = false, false
	}
	if f.finalPending == nil {
		f.finalPending = c.camera.Update(f.elapsed, true)
	} else if continuation, ok := f.finalPending.(interface{ Resume() error }); ok {

		f.finalPending = continuation.Resume()
	}
	if f.finalPending != nil {
		return f.finalPending
	}
	c.updateCall = nil
	return nil
}

func (f *sceneCameraUpdateCall) prepare(camera nap.CurrentCameraReference) error {
	if f.axis < 3 {
		var delta [9]float32
		if f.axis == 2 {
			delta = lsystem.RadiansXRotation(f.step)
		} else {
			delta = lsystem.RadiansZRotation(f.step)
		}
		local, err := camera.Local()
		if err != nil {
			return err
		}
		if f.axis == 0 {
			f.rotation = lsystem.MultiplyInstanceRotations(delta, local.Rotation, lsystem.DefinitionPrecision24)
		} else {
			f.rotation = lsystem.MultiplyInstanceRotations(local.Rotation, delta, lsystem.DefinitionPrecision24)
		}
		return nil
	}
	local, err := camera.Local()
	if err != nil {
		return err
	}
	x, y, z := pc24.SceneCameraForwardTranslation(
		local.Translation[0], local.Translation[1], local.Translation[2],
		local.Rotation[0], local.Rotation[3], local.Rotation[6], f.step)
	f.translation = [3]float32{x, y, z}
	return nil
}
