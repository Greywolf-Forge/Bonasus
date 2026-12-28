// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type ffontCompanionColorCall struct {
	input       [4]float32
	extent      float32
	rect        ffontCompanionRectangle
	translation [3]float32
	candidate   *ffontCompanion
	replaced    *ffontCompanion
	copy        ffontAVTemporary
	detached    ffontAVTemporary
	phase       uint8
	stopped     error
}

func (c *ffontCompanionColorCall) sameInput(input [4]float32) bool {
	for i, value := range input {
		if math.Float32bits(c.input[i]) != math.Float32bits(value) {
			return false
		}
	}
	return true
}

func (c *ffontCompanionColorCall) readRectangle(font *FFont) error {
	if err := font.requireReady(); err != nil {
		return err
	}
	if font.metrics == nil || !font.metrics.lineHeightKnown {
		return errors.New("FFont companion rectangle reads unknown line height")
	}
	height := float64(font.metrics.lineHeight)
	c.rect = ffontCompanionRectangle{
		math.Float32frombits(math.Float32bits(c.extent) ^ 0x80000000), c.extent,
		float32(ffontMul(height, .5)), float32(ffontMul(height, -.5)),
	}
	return nil
}

func (t *FFontText) PlateExtents() (halfWidth, halfHeight float32, err error) {
	if _, err = t.Root(); err != nil {
		return
	}
	if t.text == nil {
		return 0, 0, errors.New("FFont plate lacks generated text")
	}
	var call ffontCompanionColorCall
	if call.extent, err = t.text.maxCoordinate(); err != nil {
		return
	}
	if err = call.readRectangle(t.font); err != nil {
		return
	}
	return call.extent, call.rect[2], nil
}

func (t *FFontText) PlateGeometry() (nap.CurrentAVReference, error) {
	if _, err := t.Root(); err != nil {
		return nap.CurrentAVReference{}, err
	}
	if t.companion == nil {
		return nap.CurrentAVReference{}, nil
	}
	return t.companion.geometry.Borrow(), nil
}

func copyFFontCompanionGeometry(c *ffontCompanion, output *ffontAVTemporary) error {
	if c == nil || output == nil || !output.value.IsNull() {
		return errors.New("FFont companion copy-out lacks its actual receiver or empty local")
	}
	ref := c.geometry.Borrow()
	if !ref.IsNull() {
		if err := ref.Retain(); err != nil {
			return err
		}
	}
	output.value = ref
	return nil
}

func (t *FFontText) SetCompanionColor(input [4]float32) error {
	if t == nil || !t.initialized || t.closed || t.close != nil || t.assign != nil {
		return errors.New("FFont companion caller has no available initialized wrapper")
	}
	if t.colorCall == nil {
		t.colorCall = &ffontCompanionColorCall{input: input}
	} else if !t.colorCall.sameInput(input) {
		return errors.New("FFont companion caller has different unfinished RGBA input")
	}
	c := t.colorCall
	if c.stopped != nil {
		return c.stopped
	}
	stop := func(err error) error { c.stopped = err; return err }
	color := nap.NIFVec4{X: c.input[0], Y: c.input[1], Z: c.input[2], W: c.input[3]}
	for {
		switch c.phase {
		case 0:
			if t.text == nil {
				return stop(errors.New("FFont companion rectangle reached NULL generated text"))
			}
			extent, err := t.text.maxCoordinate()
			if err != nil {
				return stop(err)
			}
			c.extent = extent
			c.phase = 1
		case 1:
			if t.companion == nil {
				c.phase = 4
				continue
			}
			if err := c.readRectangle(t.font); err != nil {
				return stop(err)
			}
			changed, err := t.companion.updateRectangle(&c.rect)
			if err != nil {
				return stop(err)
			}
			if !changed {
				c.phase = 21
				continue
			}
			c.phase = 2
		case 2:
			c.replaced = t.companion
			if _, err := c.replaced.base.detachSelf(); err != nil {
				return err
			}
			c.phase = 3
		case 3:

			t.companion = nil
			c.phase = 4
		case 4:
			var err error
			if c.candidate == nil {
				tree, _, resolveErr := t.root.Resolve()
				if resolveErr != nil {
					return stop(resolveErr)
				}
				c.candidate, err = newFFontCompanion(tree, t.font.process, t.font.renderer)
			} else {
				err = c.candidate.resumeConstructor()
			}
			if err != nil {
				if c.candidate != nil && c.candidate.base.initPlatformCleanup {
					return err
				}
				return stop(err)
			}
			c.phase = 5
		case 5:
			t.companion = c.candidate
			if c.replaced == nil {

				if err := c.readRectangle(t.font); err != nil {
					return stop(err)
				}
			}
			c.phase = 6
		case 6:
			if err := t.companion.setup(c.rect, color); err != nil {
				return stop(err)
			}
			c.phase = 7
		case 7:
			if err := copyFFontCompanionGeometry(t.companion, &c.copy); err != nil {
				return err
			}
			c.phase = 8
		case 8:
			output, err := t.root.SetChildAt(0, c.copy.value)
			c.detached.value = output
			if err != nil {
				return stop(err)
			}
			c.phase = 9
		case 9:
			if err := c.detached.release(); err != nil {
				return err
			}
			c.phase = 10
		case 10:
			if err := c.copy.release(); err != nil {
				return err
			}
			c.phase = 11
		case 11:
			if err := copyFFontCompanionGeometry(t.companion, &c.copy); err != nil {
				return err
			}
			c.phase = 12
		case 12:
			sin, cos := pc24.SinCos(float64(math.Float32frombits(0x3fc90fdb)))
			rotation := [9]float32{1, 0, 0, 0, cos, sin, 0, -sin, cos}
			if err := c.copy.value.StoreMeshUpdateLocalRotation(rotation); err != nil {
				return stop(err)
			}
			c.phase = 13
		case 13:
			if err := c.copy.release(); err != nil {
				return err
			}
			c.phase = 14
		case 14:
			if err := copyFFontCompanionGeometry(t.companion, &c.copy); err != nil {
				return err
			}
			c.phase = 15
		case 15:
			tree, object, err := c.copy.value.Resolve()
			if err != nil {
				return stop(err)
			}
			local, err := tree.Local(object)
			if err != nil {
				return stop(err)
			}
			c.translation = local.Translation
			c.phase = 16
		case 16:
			if err := c.copy.release(); err != nil {
				return err
			}
			c.phase = 17
		case 17:
			c.translation[1] = float32(ffontAdd(float64(c.translation[1]), float64(c.rect[3])))
			c.translation[2] = float32(ffontSub(float64(c.translation[2]), 1))
			c.phase = 18
		case 18:
			if err := copyFFontCompanionGeometry(t.companion, &c.copy); err != nil {
				return err
			}
			c.phase = 19
		case 19:
			for component, value := range c.translation {
				if err := c.copy.value.StoreMeshUpdateLocalTranslation(component, value); err != nil {
					return stop(err)
				}
			}
			c.phase = 20
		case 20:
			if err := c.copy.release(); err != nil {
				return err
			}
			c.phase = 21
		case 21:
			if err := t.companion.setRGBA(color); err != nil {
				return stop(err)
			}
			c.phase = 22
		case 22:

			t.colorCall = nil
			return nil
		}
	}
}
