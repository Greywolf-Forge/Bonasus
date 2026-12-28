// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type FFontText struct {
	font      *FFont
	text      *ffontGenerated
	companion *ffontCompanion
	root      nap.CurrentAVReference

	initializeStarted bool
	initialized       bool
	initializeError   error
	assign            *ffontTextAssignCall
	colorCall         *ffontCompanionColorCall
	close             *ffontTextCloseCall
	closed            bool
}

func AllocateFFontText() *FFontText { return &FFontText{} }

func (t *FFontText) Initialize(tree *nap.CurrentTree, font *FFont) error {
	if t == nil || t.closed || t.close != nil {
		return errors.New("FFontText Initialize has no live allocated wrapper")
	}
	if t.initializeStarted {
		if t.initializeError != nil {
			return t.initializeError
		}
		return errors.New("FFontText wrapper was already initialized")
	}
	if font == nil || font.process == nil {
		return errors.New("FFontText Initialize has no constructed physical font")
	}
	if err := tree.RequireProcess(font.process.issuer); err != nil {
		return err
	}
	t.initializeStarted = true
	t.font = font
	t.text = nil
	object := tree.NewNodeWithCapacity("", 0)
	root, err := tree.AVReference(object)
	if err != nil {
		t.initializeError = err
		return err
	}
	t.root = root
	t.initialized = true
	return nil
}

func (t *FFontText) Root() (nap.CurrentAVReference, error) {
	if t == nil || !t.initialized || t.closed || t.root.IsNull() {
		return nap.CurrentAVReference{}, errors.New("FFontText has no initialized root")
	}
	if _, _, err := t.root.Resolve(); err != nil {
		return nap.CurrentAVReference{}, err
	}
	return t.root, nil
}

type ffontTextAssignCall struct {
	input     []uint16
	lift      bool
	old       *ffontGenerated
	candidate *ffontGenerated
	detached  ffontAVTemporary
	phase     uint8
	stopped   error
}

func (t *FFontText) Assign(units []uint16, lift bool) error {
	if t == nil || !t.initialized || t.closed || t.close != nil || t.colorCall != nil {
		return errors.New("FFontText Assign has no initialized available wrapper")
	}
	if t.assign == nil {
		t.assign = &ffontTextAssignCall{input: slices.Clone(units), lift: lift, old: t.text}
	} else if t.assign.lift != lift || !slices.Equal(t.assign.input, units) {
		return errors.New("FFontText has an unfinished Assign with different owned input")
	}
	c := t.assign
	if c.stopped != nil {
		return c.stopped
	}
	stop := func(err error) error { c.stopped = err; return err }
	for {
		switch c.phase {
		case 0:
			if c.old == nil {
				c.phase = 4
				continue
			}

			output, err := t.root.DetachChild(c.old.shape.Borrow())
			c.detached.value = output
			if err != nil {
				return stop(err)
			}
			c.phase = 1
		case 1:
			if err := c.detached.release(); err != nil {
				return err
			}
			c.phase = 2
		case 2:
			if err := t.root.Update(0, true); err != nil {
				return stop(err)
			}
			c.phase = 3
		case 3:
			if err := c.old.destroy(); err != nil {
				return err
			}

			c.phase = 4
		case 4:
			if err := t.font.requireReady(); err != nil {
				return stop(err)
			}
			tree, _, err := t.root.Resolve()
			if err != nil {
				return stop(err)
			}
			if err := tree.RequireProcess(t.font.process.issuer); err != nil {
				return stop(err)
			}
			color := t.font.process.issuer.ConstructionProfile().ParticleInitialColor
			origin := t.font.process.issuer.ConstructionProfile().AVOrigin

			if color.X == -1 && color.Y == -1 && color.Z == -1 && color.W == -1 {
				color = t.font.color
			}
			c.candidate = newFFontGenerated(t.font, 4, color)
			if err := c.candidate.layoutFresh(tree, c.input, origin); err != nil {
				return stop(err)
			}
			c.phase = 5
		case 5:
			t.text = c.candidate
			c.phase = 6
		case 6:
			if c.lift {
				if err := t.liftGeneratedText(); err != nil {
					return stop(err)
				}
			}
			c.phase = 7
		case 7:

			output, err := t.root.SetChildAt(1, t.text.shape.Borrow())
			c.detached.value = output
			if err != nil {
				return stop(err)
			}
			c.phase = 8
		case 8:
			if err := c.detached.release(); err != nil {
				return err
			}
			c.phase = 9
		case 9:
			if err := t.root.Update(0, true); err != nil {
				return stop(err)
			}
			c.phase = 10
		case 10:

			sin, cos := pc24.SinCos(float64(math.Float32frombits(0x3fc90fdb)))
			rotation := [9]float32{1, 0, 0, 0, cos, sin, 0, -sin, cos}
			if err := t.text.shape.Borrow().StoreMeshUpdateLocalRotation(rotation); err != nil {
				return stop(err)
			}
			c.phase = 11
		case 11:

			c.input = nil
			t.assign = nil
			return nil
		}
	}
}

func (t *FFontText) liftGeneratedText() error {
	g := t.text
	if g == nil || g.font.metrics == nil || !g.font.metrics.lineHeightKnown {
		return errors.New("FFont lift reads unwritten font line height")
	}
	ref := g.shape.Borrow()
	tree, object, err := ref.Resolve()
	if err != nil {
		return err
	}
	local, err := tree.Local(object)
	if err != nil {
		return err
	}

	delta := ffontMul(float64(g.font.metrics.lineHeight), .5)
	y := float32(ffontAdd(float64(local.Translation[1]), delta))
	for component, value := range []float32{local.Translation[0], y, local.Translation[2]} {
		if err := ref.StoreMeshUpdateLocalTranslation(component, value); err != nil {
			return err
		}
	}
	return nil
}

type ffontTextCloseCall struct {
	phase     uint8
	stopped   error
	detached  ffontAVTemporary
	companion ffontAVTemporary
}

func (t *FFontText) Destroy() error {
	if t == nil || t.closed {
		return nil
	}
	if t.assign != nil {
		return errors.New("FFontText has an unfinished Assign; no normal unwind is established")
	}
	if t.colorCall != nil {
		return errors.New("FFontText has an unfinished companion call; no normal unwind is established")
	}
	if t.initializeError != nil {
		return t.initializeError
	}
	if t.close == nil {
		t.close = &ffontTextCloseCall{}
	}
	c := t.close
	if c.stopped != nil {
		return c.stopped
	}
	stop := func(err error) error { c.stopped = err; return err }
	for {
		switch c.phase {
		case 0:
			if t.text != nil {
				output, err := t.root.DetachChild(t.text.shape.Borrow())
				c.detached.value = output
				if err != nil {
					return stop(err)
				}
			}
			c.phase = 1
		case 1:
			if err := c.detached.release(); err != nil {
				return err
			}
			c.phase = 2
		case 2:
			if t.text != nil {
				if err := t.text.destroy(); err != nil {
					return err
				}
				t.text = nil
			}
			c.phase = 3
		case 3:
			if t.companion == nil {
				c.phase = 8
				continue
			}

			ref := t.companion.geometry.Borrow()
			if !ref.IsNull() {
				if err := ref.Retain(); err != nil {
					return err
				}
			}
			c.companion.value = ref
			c.phase = 4
		case 4:
			output, err := t.root.DetachChild(c.companion.value)
			c.detached.value = output
			if err != nil {
				return stop(err)
			}
			c.phase = 5
		case 5:
			if err := c.detached.release(); err != nil {
				return err
			}
			c.phase = 6
		case 6:
			if err := c.companion.release(); err != nil {
				return err
			}
			c.phase = 7
		case 7:
			if err := t.companion.destroy(); err != nil {
				return err
			}
			t.companion = nil
			c.phase = 8
		case 8:
			t.root = nap.CurrentAVReference{}
			t.closed = true
			return nil
		}
	}
}
