// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func (g *CurrentGlobe) property(kind string) (*CurrentGeneratedProperty, error) {
	p, err := g.tree.effects.NewCurrentProperty(kind)
	if err != nil {
		return nil, err
	}

	g.properties = append(g.properties, &p)
	return &p, nil
}
func (g *CurrentGlobe) maskedProperty(kind string, andMask, orValue uint16) (*CurrentGeneratedProperty, error) {
	p, err := g.property(kind)
	if err != nil {
		return p, err
	}
	return p, p.MaskFlags(andMask, orValue)
}
func defaultGlobeTextureTransform() (NIFTextureTransformRaw, error) {
	return newCurrentTextureTransform(NIFTextureTransformRaw{Scale: NIFVec2{1, 1}, Origin: NIFVec2{.5, .5}})
}
func (g *CurrentGlobe) fileTexture(tag string) (CurrentSourceTextureReference, error) {
	p := g.inputs
	if p.MiscPath == nil {
		return CurrentSourceTextureReference{}, unsupportedCurrent("Globe reached MiscArt lookup %s", tag)
	}
	path, e := p.MiscPath(tag)
	if e != nil {
		return CurrentSourceTextureReference{}, e
	}
	if p.FileTexture == nil {
		return CurrentSourceTextureReference{}, unsupportedCurrent("globe texture loader is missing for %s", tag)
	}
	return p.FileTexture(path)
}
func (g *CurrentGlobe) attachProperties(id int, properties ...*CurrentGeneratedProperty) error {
	for _, p := range properties {
		if e := g.tree.AttachGeneratedProperty(id, p); e != nil {
			return e
		}
	}
	return nil
}
func (g *CurrentGlobe) fogMap(property *CurrentGeneratedProperty) (err error) {
	texturing, err := property.Texturing()
	if err != nil {
		return err
	}
	var transform NIFTextureTransformRaw
	var d NIFTextureDescriptorRaw
	defer func() {
		err = keepGlobeMapLocals(err, []*NIFTexturingPropertyRaw{texturing},
			[]*NIFTextureDescriptorRaw{&d}, []*NIFTextureTransformRaw{&transform})
	}()
	transform, e := g.ordinaryFogTransform()
	if e != nil {
		return e
	}
	source, e := g.inputs.FogTexture()
	if e != nil {
		return e
	}
	d, e = globeMap(source, 0, 3, 1, &transform)
	if e != nil {
		return e
	}
	return replaceGlobeMap(texturing, 1, d)
}
func (g *CurrentGlobe) initializeGraph() (err error) {
	if g.land >= 0 {
		return nil
	}
	var cloudTransform, shadowTransform NIFTextureTransformRaw
	var cloudMap, shadowMap NIFTextureDescriptorRaw
	var landMaps, cloudMaps *CurrentGeneratedProperty
	var landTexturing, cloudTexturing *NIFTexturingPropertyRaw
	defer func() {
		err = keepGlobeMapLocals(err, []*NIFTexturingPropertyRaw{cloudTexturing, landTexturing}, []*NIFTextureDescriptorRaw{&shadowMap, &cloudMap},
			[]*NIFTextureTransformRaw{&shadowTransform, &cloudTransform})
		err = keepGeneratedPropertyLocals(err, g.properties...)
	}()

	if err = constructGlobeNode(g.tree, &g.land, &g.landOwner); err != nil {
		return err
	}
	if err = constructGlobeNode(g.tree, &g.clouds, &g.cloudsOwner); err != nil {
		return err
	}
	if err = constructGlobeNode(g.tree, &g.capGroup, &g.capGroupOwner); err != nil {
		return err
	}
	specular, e := g.maskedProperty("NiSpecularProperty", 0xfffe, 0)
	if e != nil {
		return e
	}
	landMaterial, e := g.property("NiMaterialProperty")
	if e != nil {
		return e
	}
	cloudMaterial, e := g.property("NiMaterialProperty")
	if e != nil {
		return e
	}
	capMaterial, e := g.property("NiMaterialProperty")
	if e != nil {
		return e
	}
	landVertex, e := g.maskedProperty("NiVertexColorProperty", 0xffc1, 1)
	if e != nil {
		return e
	}
	cloudVertex, e := g.maskedProperty("NiVertexColorProperty", 0xffc1, 1)
	if e != nil {
		return e
	}
	capVertex, e := g.maskedProperty("NiVertexColorProperty", 0xffc1, 1)
	if e != nil {
		return e
	}
	if g.inputs.RendererPrepare == nil {
		return unsupportedCurrent("globe renderer has no preparation callback")
	}
	if e = g.inputs.RendererPrepare(); e != nil {
		return e
	}
	stencil, e := g.maskedProperty("NiStencilProperty", 0xe80d, 0x080d)
	if e != nil {
		return e
	}
	landMaps, e = g.property("NiTexturingProperty")
	if e != nil {
		return e
	}
	landTexturing, e = landMaps.Texturing()
	if e != nil {
		return e
	}
	cloudTransform, e = defaultGlobeTextureTransform()
	if e != nil {
		return e
	}
	cloudDepth, e := g.property("NiZBufferProperty")
	if e != nil {
		return e
	}
	cloudMaps, e = g.property("NiTexturingProperty")
	if e != nil {
		return e
	}
	cloudTexturing, e = cloudMaps.Texturing()
	if e != nil {
		return e
	}
	source, e := g.fileTexture("ART_GLOBEVIEW_CLOUDS")
	if e != nil {
		return e
	}
	cloudMap, e = globeMap(source, 0, 3, 2, &cloudTransform)
	if e != nil {
		return e
	}
	if e = replaceGlobeMap(cloudTexturing, 0, cloudMap); e != nil {
		return e
	}
	if e = cloudMaps.MaskFlags(0xfff5, 4); e != nil {
		return e
	}
	landAlpha, e := g.maskedProperty("NiAlphaProperty", 0xfdff, 1)
	if e != nil {
		return e
	}
	cloudAlpha, e := g.maskedProperty("NiAlphaProperty", 0xfdff, 1)
	if e != nil {
		return e
	}
	if e = g.fogMap(landMaps); e != nil {
		return e
	}
	if e = g.fogMap(cloudMaps); e != nil {
		return e
	}
	source, e = g.fileTexture("ART_GLOBEVIEW_CLOUD_SHADOWS")
	if e != nil {
		return e
	}
	shadowTransform, e = defaultGlobeTextureTransform()
	if e != nil {
		return e
	}
	shadowMap, e = globeMap(source, 0, 3, 1, &shadowTransform)
	if e != nil {
		return e
	}
	if e = replaceGlobeMap(landTexturing, 6, shadowMap); e != nil {
		return e
	}
	if e = g.tree.Attach(g.land, g.terrain.geometry, false); e != nil {
		return e
	}
	if e = g.tree.Attach(g.clouds, g.sky.geometry, false); e != nil {
		return e
	}
	for _, c := range g.caps {
		var temporary CurrentAVSlot
		node, e := c.node(&temporary)
		if e != nil {
			return abandonCurrentAssetSlots(e, false, &temporary)
		}
		if e = g.tree.Attach(g.capGroup, node, false); e != nil {
			return abandonCurrentAssetSlots(e, false, &temporary)
		}

		if e = temporary.Clear(); e != nil {
			return abandonCurrentAssetSlots(e, true, &temporary)
		}
	}
	for _, child := range []int{g.capGroup, g.land, g.clouds} {
		if e = g.tree.Attach(g.root, child, false); e != nil {
			return e
		}
	}
	if e = g.initializeNight(); e != nil {
		return e
	}
	ref := g.lightOwner.Borrow()
	if ref.IsNull() {
		return errors.New("Globe graph lost its actual B8 owner")
	}
	if e = g.tree.AttachEffectReference(g.root, ref); e != nil {
		return e
	}
	if e = g.attachProperties(g.land, landVertex, landAlpha, landMaterial, specular, landMaps, stencil); e != nil {
		return e
	}
	if e = g.attachProperties(g.clouds, cloudMaterial, cloudVertex, cloudMaps, cloudAlpha, cloudDepth, stencil); e != nil {
		return e
	}
	if e = g.attachProperties(g.capGroup, capVertex, capMaterial); e != nil {
		return e
	}
	width, height, e := g.dimensions()
	if e != nil {
		return e
	}
	translation := globeVec{float32(pc24.Mul(float64(width), -.5)), float32(pc24.Mul(float64(height), -.5)), 0}
	for _, id := range []int{g.land, g.clouds} {
		local, e := g.tree.Local(id)
		if e != nil {
			return e
		}
		local.Translation = translation
		if e = g.tree.SetLocal(id, local); e != nil {
			return e
		}
	}

	if e = g.tree.Update(g.light, CurrentUpdate{VisitHidden: true}); e != nil {
		return e
	}
	if e = g.tree.UpdateNodeModelBound(g.root); e != nil {
		return e
	}
	if e = g.tree.PrepareUnitProperties(g.root); e != nil {
		return e
	}
	if e = g.tree.RefreshLightScopes(g.root); e != nil {
		return e
	}
	return g.tree.Update(g.root, CurrentUpdate{VisitHidden: true})
}
func (c *currentGlobeCap) node(output *CurrentAVSlot) (int, error) {
	if output == nil || !output.Borrow().IsNull() {
		return -1, errors.New("globe cap has no output slot")
	}
	if c.overlay < 0 {
		return -1, unsupportedCurrent("globe cap overlay must exist before attachment")
	}
	if c.wrapper < 0 {

		if e := constructGlobeNode(c.tree, &c.wrapper, &c.wrapperOwner); e != nil {
			return c.wrapper, e
		}
		if e := c.tree.Attach(c.wrapper, c.overlay, false); e != nil {
			return c.wrapper, e
		}
		if e := c.tree.Update(c.wrapper, CurrentUpdate{VisitHidden: true}); e != nil {
			return c.wrapper, e
		}
	}
	ref := c.wrapperOwner.Borrow()
	if ref.IsNull() {
		return c.wrapper, errors.New("Globe cap lost its actual +44 owner")
	}

	return c.wrapper, output.Set(ref)
}
func (g *CurrentGlobe) initializeNight() error {
	if g.night != nil {
		return nil
	}
	if g.inputs.MiscPath == nil {
		return unsupportedCurrent("globe requires NIGHTSKY art")
	}
	path, e := g.inputs.MiscPath("ART_GLOBEVIEW_NIGHTSKY")
	if e != nil {
		return e
	}
	asset, e := g.assets.Acquire(path, 8)
	if e != nil {
		return e
	}
	if asset == nil {
		return errors.New("NIGHTSKY has no acquired physical output")
	}
	if asset.Origin == nil {
		return abandonCurrentAssetSlots(errors.New("NIGHTSKY has no acquired physical SOURCE"), false, asset.root)
	}
	ref, e := asset.RootReference()
	if e != nil {
		return abandonCurrentAssetSlots(e, false, asset.root)
	}

	e = g.nightOwner.Set(ref)
	if g.nightOwner.Borrow() == ref {
		g.night = asset
	}
	if e != nil {
		return abandonCurrentAssetSlots(e, false, asset.root)
	}
	if e = asset.ReleaseRoot(); e != nil {
		return abandonCurrentAssetSlots(e, true, asset.root)
	}
	tree, id := asset.Origin.tree, asset.Origin.root
	if e = tree.DisableGeometryDepth(id); e != nil {
		return e
	}
	local, e := tree.Local(id)
	if e != nil {
		return e
	}
	local.Rotation = globeRotateX(math.Float32frombits(0x3fc90fdb))
	if e = tree.SetLocal(id, local); e != nil {
		return e
	}
	if e = tree.Update(id, CurrentUpdate{VisitHidden: true}); e != nil {
		return e
	}
	if e = tree.PrepareUnitProperties(id); e != nil {
		return e
	}
	if e = tree.RefreshLightScopes(id); e != nil {
		return e
	}
	return tree.Update(id, CurrentUpdate{VisitHidden: true})
}
