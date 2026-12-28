// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
)

type CurrentGlobeInputs struct {
	DetailFirstKey      func(string) (float32, error)
	Landscape           func() (GlobeLandscapeSource, error)
	Quality             func() (int32, error)
	PlotSize            func() (float32, error)
	Current             func() (*CurrentGlobe, error)
	WrapX, WrapY        func() (bool, error)
	MapWidth, MapHeight func() (int32, error)
	MiscPath            func(string) (string, error)
	FileTexture         func(string) (CurrentSourceTextureReference, error)
	FogTexture          func() (CurrentSourceTextureReference, error)
	TextureDimension    func(CurrentSourceTextureReference, bool) (uint32, error)
	RendererPrepare     func() error
	Dirty               func(int32, bool) error
}

type CurrentGlobe struct {
	self                                             *CurrentGlobe
	byte4, byteF4, byte128                           uint8
	drawLightRotation                                [9]float32
	drawLightRotationKnown                           bool
	tree                                             *CurrentTree
	assets                                           *CurrentAssets
	fields                                           *GlobeProcessFields
	parameters                                       currentGlobeParameters
	surfaceView                                      *GlobeSurface
	terrain, sky                                     *currentGlobeGrid
	caps                                             [2]*currentGlobeCap
	root, land, clouds, capGroup, light              int
	rootOwner, landOwner, cloudsOwner, capGroupOwner CurrentAVSlot
	lightOwner                                       CurrentEffectSlot
	night                                            *CurrentAsset
	nightOwner                                       CurrentAVSlot
	properties                                       []*CurrentGeneratedProperty
	inputs                                           CurrentGlobeInputs
	initialized, attempted, retired                  bool
	failure                                          error
	retirementAttempted                              bool
	retirementFailure                                error
	dirty                                            bool
	textureUpdates                                   []*currentGlobeTextureUpdate
	pendingLayerMap                                  *NIFTextureDescriptorRaw
	layerMapCall                                     *currentGlobeLayerMapCall
}

func NewCurrentGlobe(assets *CurrentAssets, process *EffectIssuer, fields *GlobeProcessFields) (*CurrentGlobe, error) {
	if assets == nil || process == nil || fields == nil {
		return nil, errors.New("Globe constructor has no physical graphics/process owner")
	}
	tree, err := assets.NewPlotTree()
	if err != nil {
		return nil, err
	}
	g := &CurrentGlobe{tree: tree, assets: assets, fields: fields, parameters: newGlobeParameters(), root: -1, land: -1, clouds: -1, capGroup: -1, light: -1, dirty: true}
	g.self = g
	g.byte4 = 1
	g.byteF4 = 0
	g.byte128 = 0
	g.terrain = &currentGlobeGrid{geometry: -1}
	g.sky = &currentGlobeGrid{geometry: -1}
	g.caps = [2]*currentGlobeCap{{tree: tree, working: -1, overlay: -1, wrapper: -1}, {tree: tree, working: -1, overlay: -1, wrapper: -1}}

	if err = constructGlobeNode(tree, &g.root, &g.rootOwner); err != nil {
		return g, err
	}
	g.light, err = tree.NewDynamicEffect(process, DynamicDirectionalLight, "")
	if err != nil {
		return g, err
	}
	ref, err := tree.EffectReference(g.light)
	if err != nil {
		return g, err
	}

	return g, g.lightOwner.Set(ref)
}

func (g *CurrentGlobe) Initialize(in CurrentGlobeInputs) (err error) {
	if g == nil || g.retired || g.attempted {
		return errors.New("Globe initialization has no fresh physical constructor")
	}
	g.attempted = true
	g.inputs = in
	defer func() { g.failure = err }()

	if err = g.initializeParameters(0); err != nil {
		return err
	}
	if err = g.initializeGraph(); err != nil {
		return err
	}
	if in.Dirty == nil {
		return unsupportedCurrent("globe update needs a dirty flag handler")
	}
	if err = in.Dirty(0, true); err != nil {
		return err
	}
	g.initialized = true
	return nil
}
func (g *CurrentGlobe) Ready() error {
	if g == nil || g.retired || !g.initialized {
		return errors.Join(errors.New("Globe owner is not fully constructed"), func() error {
			if g != nil {
				return g.failure
			}
			return nil
		}())
	}
	return nil
}
func (g *CurrentGlobe) dimensions() (float32, float32, error) {
	if g.inputs.Landscape == nil {
		return 0, 0, unsupportedCurrent("globe update needs terrain")
	}
	s, err := g.inputs.Landscape()
	if err != nil {
		return 0, 0, err
	}
	return globeSourceExtent(s.GridX, s.SpacingX, s.PlotSize), globeSourceExtent(s.GridY, s.SpacingY, s.PlotSize), nil
}
func (g *CurrentGlobe) initializeParameters(curvature float32) error {
	p := g.inputs
	err := g.parameters.read(curvature, globeParameterInputs{firstKey: p.DetailFirstKey, landscape: p.Landscape, quality: p.Quality, wrapY: p.WrapY})
	if err != nil {
		return err
	}
	q := &g.parameters
	s, err := p.Landscape()
	if err != nil {
		return err
	}
	if err = s.validate(); err != nil {
		return err
	}
	height := globeHeight{landscape: &s, bias: q.bias}
	g.terrain.height = height
	if err = g.terrain.initialize(g.tree, q.terrainSegments, q.width, q.height); err != nil {
		return err
	}
	if err = g.terrain.rebuild(height, curvature, p.WrapX, p.WrapY); err != nil {
		return err
	}
	if err = g.sky.initialize(g.tree, q.skySegments, q.width, q.height); err != nil {
		return err
	}
	g.sky.height = globeHeight{constant: q.skyHeight}
	if err = g.sky.rebuild(g.sky.height, curvature, p.WrapX, p.WrapY); err != nil {
		return err
	}
	for index, c := range g.caps {
		c.first = index == 0
		if p.MiscPath == nil {
			return unsupportedCurrent("globe cap requires WORLD_CAP art")
		}
		path, e := p.MiscPath("ART_GLOBEVIEW_WORLD_CAP")
		if e != nil {
			return e
		}
		if e = c.acquireGeometry(g.assets, path, g.terrain, height, g.dimensions, g.fields, p.WrapX, p.WrapY); e != nil {
			return e
		}
		if e = c.assignIce(p); e != nil {
			return e
		}
		if e = c.assignFog(p); e != nil {
			return e
		}
	}
	return nil
}
func (g *CurrentGlobe) ordinaryFogTransform() (NIFTextureTransformRaw, error) {
	p := g.inputs
	if p.FogTexture == nil || p.TextureDimension == nil {
		return NIFTextureTransformRaw{}, unsupportedCurrent("globe cap needs fog texture dimensions")
	}
	f, e := p.FogTexture()
	if e != nil {
		return NIFTextureTransformRaw{}, e
	}
	w, e := p.TextureDimension(f, false)
	if e != nil {
		return NIFTextureTransformRaw{}, e
	}
	f, e = p.FogTexture()
	if e != nil {
		return NIFTextureTransformRaw{}, e
	}
	h, e := p.TextureDimension(f, true)
	if e != nil {
		return NIFTextureTransformRaw{}, e
	}
	if p.MapWidth == nil {
		return NIFTextureTransformRaw{}, unsupportedCurrent("Globe Fog map needs reached Map width receiver")
	}
	x, e := p.MapWidth()
	if e != nil {
		return NIFTextureTransformRaw{}, e
	}
	sx := float32(pc24.Div(float64(int32(uint32(x)*4)), float64(float32(w))))
	if p.MapHeight == nil {
		return NIFTextureTransformRaw{}, unsupportedCurrent("Globe Fog map needs reached Map height receiver")
	}
	y, e := p.MapHeight()
	if e != nil {
		return NIFTextureTransformRaw{}, e
	}
	sy := float32(pc24.Div(float64(int32(uint32(y)*4)), float64(float32(h))))
	t, e := newCurrentTextureTransform(NIFTextureTransformRaw{Scale: NIFVec2{1, 1}, Origin: NIFVec2{.5, .5}})
	if e != nil {
		return t, e
	}
	t.setCurrentTextureScale(NIFVec2{sx, sy})
	return t, nil
}
