// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

type ffontCompanion struct {
	base      ffontCompanionBase
	rect      ffontCompanionRectangle
	texturing nap.CurrentPropertySlot
	texture   nap.CurrentTextureSlot
	material  nap.CurrentPropertySlot
	alpha     nap.CurrentPropertySlot
	geometry  nap.CurrentAVSlot
	flag1A0   byte
	rgba      nap.NIFVec4

	constructed   bool
	setupStarted  bool
	setupReturned bool
	setupPhase    string
	setupError    error
	setupOutput   ffontAVTemporary
	setupShape    nap.CurrentAVReference
	setupStrip    *ffontCompanionStripCall
	setupArgument nap.CurrentTextureReference
	setupProperty nap.CurrentPropertyReference
	updateError   error
	close         *ffontCompanionCloseCall
	textureCall   *ffontCompanionTextureCall
	destroyed     bool
}

func newFFontCompanion(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource) (*ffontCompanion, error) {
	c := &ffontCompanion{}
	if err := c.base.initialize(tree, process, renderer); err != nil {
		return c, err
	}
	return c, c.finishConstruction()
}

func (c *ffontCompanion) resumeConstructor() error {
	if c == nil || c.constructed || !c.base.initPlatformCleanup {
		return errors.New("FFont companion has no pending constructor platform cleanup")
	}
	if err := c.base.initialize(nil, nil, nil); err != nil {
		return err
	}
	return c.finishConstruction()
}

func (c *ffontCompanion) finishConstruction() error {

	c.rect = ffontCompanionRectangle{}
	c.texturing = nap.CurrentPropertySlot{}
	c.texture = nap.CurrentTextureSlot{}
	c.material = nap.CurrentPropertySlot{}
	c.alpha = nap.CurrentPropertySlot{}
	c.geometry = nap.CurrentAVSlot{}
	c.flag1A0 = 1
	c.rgba = nap.NIFVec4{}

	c.constructed = true

	return c.base.av.BindFxWidgetTerminal(c)
}

func (c *ffontCompanion) setup(rect ffontCompanionRectangle, color nap.NIFVec4) error {
	return c.setupWithTexture(rect, nap.CurrentTextureReference{}, nil, color, 1)
}

func (c *ffontCompanion) setupWithTexture(rect ffontCompanionRectangle,
	argument nap.CurrentTextureReference, uv *ffontCompanionRectangle,
	color nap.NIFVec4, filter uint32,
) error {
	if c == nil || !c.constructed || c.destroyed || c.close != nil {
		return errors.New("FFont companion setup has no live constructed receiver")
	}
	if c.setupStarted {
		if c.setupError != nil {
			return c.setupError
		}
		return errors.New("FFont companion setup was already entered")
	}
	c.setupStarted = true
	c.setupArgument = argument
	stop := func(err error) error { c.setupError = err; return err }
	c.rect = rect
	c.setupPhase = "font quad: retain texture"
	if err := c.texture.Set(argument); err != nil {
		return stop(err)
	}
	if !c.geometry.Borrow().IsNull() {
		c.setupPhase = "font quad: detach old geometry"
		output, err := c.base.av.DetachChild(c.geometry.Borrow())
		c.setupOutput.value = output
		if err != nil {
			return stop(err)
		}
		c.setupPhase = "font quad: release detached geometry"
		if err := c.setupOutput.release(); err != nil {
			return stop(err)
		}
	}
	c.setupPhase = "font quad: center rectangle"
	x, z := c.rect.center()
	tree, _, err := c.base.av.Resolve()
	if err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: build strip"
	c.setupStrip = newFFontCompanionStripCall(tree, &c.rect, c.texture.Borrow(), uv)
	c.setupShape, err = c.setupStrip.run()
	if err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: retain geometry"
	if err := c.geometry.Set(c.setupShape); err != nil {
		return stop(err)
	}
	c.setupShape = nap.CurrentAVReference{}
	c.setupPhase = "font quad: set position"
	if err := storeFFontCompanionPosition(c.base.av, [3]float32{x, z, math.Float32frombits(0xbdcccccd)}); err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: create texturing property"
	c.setupProperty, err = c.base.process.issuer.NewCurrentProperty("NiTexturingProperty")
	if err != nil {
		return stop(err)
	}
	if err := c.texturing.Set(c.setupProperty); err != nil {
		return stop(err)
	}
	c.setupProperty = nap.CurrentPropertyReference{}
	c.setupPhase = "font quad: set base texture and filter"
	texturing, err := c.texturing.Borrow().Texturing()
	if err != nil {
		return stop(err)
	}
	texture := c.texture.Borrow()
	baseMap, err := texturing.EnsureCurrentBaseMap()
	if err != nil {
		return stop(err)
	}
	if err := baseMap.SetCurrentTexture(texture); err != nil {
		return stop(err)
	}
	texturing, err = c.texturing.Borrow().Texturing()
	if err != nil {
		return stop(err)
	}
	if err := texturing.SetCurrentBaseFilter(filter); err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: create material"
	c.setupProperty, err = c.base.process.issuer.NewCurrentProperty("NiMaterialProperty")
	if err != nil {
		return stop(err)
	}
	if err := c.material.Set(c.setupProperty); err != nil {
		return stop(err)
	}
	c.setupProperty = nap.CurrentPropertyReference{}
	c.setupPhase = "font quad: initialize material"
	if err := c.initializeMaterial(color); err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: create alpha property"
	c.setupProperty, err = c.base.process.issuer.NewCurrentProperty("NiAlphaProperty")
	if err != nil {
		return stop(err)
	}
	if err := c.alpha.Set(c.setupProperty); err != nil {
		return stop(err)
	}
	c.setupProperty = nap.CurrentPropertyReference{}
	c.setupPhase = "font quad: set alpha masks"
	for _, mask := range [][2]uint16{
		{0xffff, 1}, {0xffed, 0x000c}, {0xfeff, 0x00e0},
		{0xffff, 0x0200}, {0xf3ff, 0x1000},
	} {
		if err := c.alpha.Borrow().MaskFlags(mask[0], mask[1]); err != nil {
			return stop(err)
		}
	}
	alpha, err := c.alpha.Borrow().Alpha()
	if err != nil {
		return stop(err)
	}
	alpha.Threshold = 0
	c.setupPhase = "font quad: attach render properties"
	for _, property := range []*nap.CurrentPropertySlot{&c.material, &c.texturing, &c.alpha} {
		tree, object, err := c.geometry.Borrow().Resolve()
		if err != nil {
			return stop(err)
		}
		if err := tree.AttachPropertyReference(object, property.Borrow()); err != nil {
			return stop(err)
		}
	}
	c.setupPhase = "font quad: attach geometry"
	tree, parent, err := c.base.av.Resolve()
	if err != nil {
		return stop(err)
	}
	childTree, child, err := c.geometry.Borrow().Resolve()
	if err != nil {
		return stop(err)
	}
	if childTree != tree {
		return stop(errors.New("FFont companion attach lost its actual CURRENT namespace"))
	}
	if err := tree.Attach(parent, child, true); err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: update geometry"
	if err := c.base.av.Update(0, true); err != nil {
		return stop(err)
	}
	c.setupPhase = "font quad: refresh properties"
	tree, parent, err = c.base.av.Resolve()
	if err != nil {
		return stop(err)
	}
	if err := tree.PrepareUnitProperties(parent); err != nil {
		return stop(err)
	}

	c.setupPhase = "font quad: release input texture"
	if err := c.setupArgument.Release(); err != nil {
		return stop(err)
	}
	c.setupArgument = nap.CurrentTextureReference{}
	c.setupPhase = "font quad: complete"
	c.setupReturned = true
	return nil
}

func (c *ffontCompanion) initializeMaterial(color nap.NIFVec4) error {
	rgb := nap.NIFVec3{X: color.X, Y: color.Y, Z: color.Z}
	ref := c.material.Borrow()
	if err := ref.AdvanceMaterialRevision(); err != nil {
		return err
	}
	material, err := ref.Material()
	if err != nil {
		return err
	}
	material.Ambient = rgb
	ref = c.material.Borrow()
	if err := ref.AdvanceMaterialRevision(); err != nil {
		return err
	}
	material, err = ref.Material()
	if err != nil {
		return err
	}
	material.Diffuse = rgb
	ref = c.material.Borrow()
	material, err = ref.Material()
	if err != nil {
		return err
	}
	material.Emissive = rgb
	if err := ref.AdvanceMaterialRevision(); err != nil {
		return err
	}
	return c.material.Borrow().SetMaterialAlpha(color.W)
}

func (c *ffontCompanion) updateRectangle(rect *ffontCompanionRectangle) (bool, error) {
	if c == nil || !c.setupReturned || c.destroyed || c.close != nil {
		return false, errors.New("FFont rectangle update has no normally constructed companion")
	}
	if c.updateError != nil {
		return false, c.updateError
	}
	changed, err := updateFFontCompanionRectangle(c.base.process.issuer, c.base.av, &c.geometry, &c.rect, rect, true, false)
	if err != nil {
		c.updateError = err
	}
	return changed, err
}

func (c *ffontCompanion) setRGBA(color nap.NIFVec4) error {
	if c == nil || !c.setupReturned || c.destroyed || c.close != nil {
		return errors.New("FFont material setter has no live constructed companion")
	}
	if err := c.material.Borrow().SetMaterialRGBA(color); err != nil {
		return err
	}
	c.rgba = color
	return nil
}
