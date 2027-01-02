// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type FogEffectGeometry struct {
	MapSize     image.Point
	Samples     [2]uint32
	Spacing     [2]float32
	TerrainSpan float32
}

type FogEffect struct {
	primary           nap.CurrentSourceTextureSlot
	effect            nap.CurrentEffectSlot
	tree              *nap.CurrentTree
	object            int
	mapSize           image.Point
	transition        presentation.FogTransition
	projection        [9]float32
	translation       nap.NIFVec3
	projected         bool
	shaderMatrix      [16]uint32
	shaderMatrixReady bool
	failure           error
	unfinished        nap.CurrentSourceTextureReference
	retired           bool
}

func FogGeometry(mapSize image.Point, width, height int, span float32) (FogEffectGeometry, error) {
	if mapSize.X <= 0 || mapSize.Y <= 0 || width <= 1 || height <= 1 || uint64(width) > math.MaxUint32 || uint64(height) > math.MaxUint32 ||
		!(span > 0) || math.IsInf(float64(span), 0) {
		return FogEffectGeometry{}, errors.New("FoW geometry has invalid actual source grid extents")
	}
	spacing := float32(pc24.Div(float64(span), 16))
	return FogEffectGeometry{MapSize: mapSize, Samples: [2]uint32{uint32(width), uint32(height)},
		Spacing: [2]float32{spacing, spacing}, TerrainSpan: span}, nil
}

func (fog *FogEffect) Prepare(assets *nap.CurrentAssets) (*nap.CurrentEffectObservation, error) {
	source, err := fog.SourceTexture()
	if err != nil {
		return nil, err
	}
	accepted, err := assets.PrepareCurrentSourceTexture(source)
	if err != nil {
		return nil, err
	}
	if !accepted {
		return nil, &nap.UnsupportedCurrent{Operation: "FoW source renderer rejected actual Create/Update preparation"}
	}
	effect, err := fog.EffectReference()
	if err != nil {
		return nil, err
	}
	return effect.Observe()
}

func NewFogEffect(assets *nap.CurrentAssets, process *nap.EffectIssuer, geometry FogEffectGeometry) (f *FogEffect, err error) {
	if assets == nil || process == nil {
		return nil, errors.New("FoW construction requires the actual asset/process owner")
	}
	f = &FogEffect{object: -1, mapSize: geometry.MapSize}
	defer func() { f.failure = err }()
	width, err := fogEffectBacking(geometry.MapSize.X)
	if err != nil {
		return f, err
	}
	height, err := fogEffectBacking(geometry.MapSize.Y)
	if err != nil {
		return f, err
	}
	size := uint64(width) * uint64(height) * 4
	if size > math.MaxUint32 || size > uint64(math.MaxInt) {
		return f, errors.New("FoW pixel storage exceeds its source DWORD extent")
	}
	value := fogEffectPixelFormat()
	value.Palette, value.Faces, value.BytesPerPixel = -1, 1, 4
	value.BytesPerFace = uint32(size)
	value.MipMaps = []nap.NIFMipMap{{Width: width, Height: height}}
	value.Pixels = make([]byte, int(size))
	pixels, err := nap.NewCurrentPixelData(value)
	if err != nil {
		return f, err
	}

	defer pixels.Release()
	source, err := assets.AcquireSourceTexture("CvFogWar", pixels, nil, 0)
	if err != nil {
		f.unfinished = source
		return f, err
	}
	if err = f.primary.Set(source); err != nil {
		return f, err
	}
	if source.IsNull() {
		return f, &nap.UnsupportedCurrent{Operation: "fog effect has no compatible primary texture"}
	}
	if err = source.SetStatic(false); err != nil {
		return f, err
	}
	f.tree, err = assets.NewPlotTree()
	if err != nil {
		return f, err
	}
	f.object, err = f.tree.NewDynamicEffect(process, nap.DynamicTextureEffect, "")
	if err != nil {
		return f, err
	}
	effect, err := f.tree.EffectReference(f.object)
	if err != nil {
		return f, err
	}
	if err = f.effect.Set(effect); err != nil {
		return f, err
	}

	if err = f.tree.SetName(f.object, "FOWEffect"); err != nil {
		return f, err
	}

	textureWidth, err := fogEffectTextureDimension(source, false)
	if err != nil {
		return f, err
	}
	textureHeight, err := fogEffectTextureDimension(source, true)
	if err != nil {
		return f, err
	}
	matrix, translation := fogEffectProjection(geometry, textureWidth, textureHeight, process.ConstructionProfile().FoWMatrix)
	if err = f.tree.SetTextureEffectProjection(f.object, matrix); err != nil {
		return f, err
	}
	if err = f.tree.SetTextureEffectTranslation(f.object, translation); err != nil {
		return f, err
	}
	local, err := f.tree.Local(f.object)
	if err != nil {
		return f, err
	}

	local.Scale = 1
	if err = f.tree.SetLocal(f.object, local); err != nil {
		return f, err
	}
	if err = f.tree.SetTextureEffectSourceTexture(f.object, source); err != nil {
		return f, err
	}
	if err = f.tree.SetTextureEffectType(f.object, 1); err != nil {
		return f, err
	}
	if err = f.tree.SetTextureEffectFilter(f.object, 1); err != nil {
		return f, err
	}
	if err = f.tree.SetTextureEffectClamp(f.object, 3); err != nil {
		return f, err
	}
	if err = f.tree.SetTextureEffectGeneration(f.object, 0); err != nil {
		return f, err
	}
	if err = f.tree.UpdateTextureEffectDerived(f.object); err != nil {
		return f, err
	}

	if err = f.tree.SetEnvironmentEnabled(f.object, true); err != nil {
		return f, err
	}
	state, err := f.tree.CurrentTextureEffect(f.object)
	if err != nil {
		return f, err
	}
	f.projection, f.translation, f.projected = state.DerivedProjection, state.DerivedTranslation, true

	if err = f.writeShaderMatrix(geometry); err != nil {
		return f, err
	}
	return f, nil
}

func (f *FogEffect) SourceTexture() (nap.CurrentSourceTextureReference, error) {
	if f == nil || f.retired {
		return nap.CurrentSourceTextureReference{}, errors.New("FoW manager has no live source slot")
	}
	return f.primary.Borrow(), nil
}
func (f *FogEffect) EffectReference() (nap.CurrentEffectReference, error) {
	if f == nil || f.retired {
		return nap.CurrentEffectReference{}, errors.New("FoW manager has no live effect slot")
	}
	return f.effect.Borrow(), nil
}

func (f *FogEffect) DerivedProjection() ([9]float32, nap.NIFVec3, bool) {
	if f == nil || f.retired {
		return [9]float32{}, nap.NIFVec3{}, false
	}
	return f.projection, f.translation, f.projected
}

func (f *FogEffect) ShaderMatrix() ([16]uint32, error) {
	if f == nil || f.retired {
		return [16]uint32{}, errors.New("FoW shader matrix has no live manager")
	}
	if f.failure != nil {
		return [16]uint32{}, f.failure
	}
	effect := f.effect.Borrow()
	if !f.shaderMatrixReady || f.primary.Borrow().IsNull() || effect.IsNull() {
		return [16]uint32{}, errors.New("FoW shader matrix construction is incomplete")
	}

	if count, err := effect.ReferenceCount(); err != nil || count == 0 {
		return [16]uint32{}, errors.Join(err, errors.New("FoW shader matrix effect is retiring"))
	}
	return f.shaderMatrix, nil
}

func (f *FogEffect) writeShaderMatrix(g FogEffectGeometry) error {
	source := f.primary.Borrow()
	if source.IsNull() {
		return nil
	}
	width, err := fogEffectTextureDimension(source, false)
	if err != nil {
		return err
	}
	height, err := fogEffectTextureDimension(source, true)
	if err != nil {
		return err
	}

	f.shaderMatrix = fogEffectShaderMatrix(g, width, height)
	f.shaderMatrixReady = true
	return nil
}

func (f *FogEffect) TakeUnfinishedTexture() nap.CurrentSourceTextureReference {
	if f == nil {
		return nap.CurrentSourceTextureReference{}
	}
	ref := f.unfinished
	f.unfinished = nap.CurrentSourceTextureReference{}
	return ref
}

func (f *FogEffect) UpdateVisibility(view *presentation.Visibility) error {
	return f.targetVisibility(view, false)
}

func (f *FogEffect) targetVisibility(view *presentation.Visibility, animate bool) error {
	if f == nil || f.retired {
		return errors.New("FoW update has no live manager")
	}
	if f.failure != nil {
		return f.failure
	}
	if view == nil || view.Size() != f.mapSize {
		return errors.New("FoW visibility belongs to different map geometry")
	}
	raster, err := f.transition.Target(view, animate)
	if err != nil {
		return err
	}
	return f.writeVisibility(raster)
}

func (f *FogEffect) writeVisibility(raster *image.NRGBA) error {
	pixels, err := f.primary.Borrow().PixelData()
	if err != nil {
		return err
	}
	if pixels == nil {
		return &nap.UnsupportedCurrent{Operation: "FoW source pixels were actually dropped"}
	}
	observation, err := pixels.Observe()
	if err != nil {
		return err
	}
	current, size := observation.Layout()
	format := fogEffectPixelFormat()
	if current.Format != format.Format || current.BitsPerPixel != format.BitsPerPixel ||
		current.Flags != format.Flags || current.Tiling != format.Tiling ||
		current.RendererHint != format.RendererHint || current.ExtraData != format.ExtraData ||
		current.Channels != format.Channels || current.Palette != -1 ||
		current.Faces != 1 || current.BytesPerPixel != 4 || len(current.MipMaps) != 1 {
		return &nap.UnsupportedCurrent{Operation: "FoW cache hit has another actual pixel format"}
	}
	mip := current.MipMaps[0]
	if mip.Offset != 0 || mip.Width != uint32(raster.Rect.Dx()) ||
		mip.Height != uint32(raster.Rect.Dy()) || size != len(raster.Pix) {
		return &nap.UnsupportedCurrent{Operation: "FoW cache hit has different retained storage dimensions"}
	}

	if observation.PixelsEqual(raster.Pix) {
		return nil
	}
	return pixels.ReplacePixels(raster.Pix)
}

func (f *FogEffect) Release() error {
	if f == nil || f.retired {
		return nil
	}
	if !f.unfinished.IsNull() {
		return &nap.UnsupportedCurrent{Operation: "FoW unfinished texture construction requires its actual owner"}
	}
	if !f.effect.Borrow().IsNull() {
		if err := f.effect.Clear(); err != nil {
			return err
		}
		f.tree, f.object = nil, -1
	}
	if err := f.primary.Clear(); err != nil {
		return err
	}
	f.transition = presentation.FogTransition{}
	f.retired = true
	return nil
}

func fogEffectBacking(plots int) (uint32, error) {
	if plots <= 0 || uint64(plots) > (math.MaxUint32-23)/4 {
		return 0, errors.New("invalid FoW map extent")
	}

	n := uint32(plots)*4 + 23
	exponent := bits.Len32(n)
	if exponent == 32 {
		return 0, errors.New("FoW backing extent overflows source DWORD")
	}
	return uint32(1) << exponent, nil
}

func fogEffectPixelFormat() nap.NIFPixelData {

	return nap.NIFPixelData{
		Format: 1, BitsPerPixel: 32, Flags: 1, RendererHint: math.MaxUint32,
		Channels: [4]nap.NIFPixelChannel{
			{Type: 2, Bits: 8, Signed: true}, {Type: 1, Bits: 8, Signed: true},
			{Type: 0, Bits: 8, Signed: true}, {Type: 3, Bits: 8, Signed: true},
		},
	}
}

func fogEffectTextureDimension(source nap.CurrentSourceTextureReference, height bool) (uint32, error) {
	resident, err := source.Resident()
	if err != nil {
		return 0, err
	}
	if resident != nil {

		if height {
			if value, ok := resident.(interface{ SourceTextureHeight() uint32 }); ok {
				return value.SourceTextureHeight(), nil
			}
		} else if value, ok := resident.(interface{ SourceTextureWidth() uint32 }); ok {
			return value.SourceTextureWidth(), nil
		}
		return 0, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("FoW actual resident lacks source dimension getter (height=%v)", height)}
	}
	pixels, err := source.PixelData()
	if err != nil || pixels == nil {
		return 0, err
	}
	observed, err := pixels.Observe()
	if err != nil {
		return 0, err
	}
	value := observed.Value()
	if len(value.MipMaps) == 0 {
		return 0, errors.New("FoW physical pixels lack their first dimension")
	}
	if height {
		return value.MipMaps[0].Height, nil
	}
	return value.MipMaps[0].Width, nil
}

func fogEffectUnsigned(value uint32) float64 {
	result := float64(int32(value))
	if int32(value) < 0 {
		result = pc24.Add(result, 4294967296)
	}
	return result
}

func fogEffectProjection(g FogEffectGeometry, width, height uint32, matrix [9]float32) ([9]float32, nap.NIFVec3) {

	tw, th := float32(fogEffectUnsigned(width)), float32(fogEffectUnsigned(height))
	dx := float32(pc24.Sub(pc24.Mul(pc24.Sub(fogEffectUnsigned(g.Samples[0]), 1), float64(g.Spacing[0])), float64(g.TerrainSpan)))
	dy := float32(pc24.Sub(pc24.Mul(pc24.Sub(fogEffectUnsigned(g.Samples[1]), 1), float64(g.Spacing[1])), float64(g.TerrainSpan)))

	qx := float32(pc24.Div(float64(int32(uint32(g.MapSize.X)*4)), float64(tw)))
	qy := pc24.Div(float64(int32(uint32(g.MapSize.Y)*4)), float64(th))
	matrix[0] = float32(pc24.Div(float64(qx), float64(dx)))
	matrix[4] = float32(-pc24.Div(qy, float64(dy)))
	return matrix, nap.NIFVec3{X: float32(pc24.Mul(float64(qx), .5)), Y: float32(pc24.Mul(qy, .5))}
}

func fogEffectShaderMatrix(g FogEffectGeometry, width, height uint32) [16]uint32 {

	tw, th := float32(fogEffectUnsigned(width)), float32(fogEffectUnsigned(height))
	dx := float32(pc24.Sub(pc24.Mul(pc24.Sub(fogEffectUnsigned(g.Samples[0]), 1), float64(g.Spacing[0])), float64(g.TerrainSpan)))
	dy := float32(pc24.Sub(pc24.Mul(pc24.Sub(fogEffectUnsigned(g.Samples[1]), 1), float64(g.Spacing[1])), float64(g.TerrainSpan)))
	qx := float32(pc24.Div(float64(int32(uint32(g.MapSize.X)*4)), float64(tw)))
	qy := pc24.Div(float64(int32(uint32(g.MapSize.Y)*4)), float64(th))
	return [16]uint32{
		math.Float32bits(float32(pc24.Div(float64(qx), float64(dx)))), 0, 0, 0,
		0, math.Float32bits(float32(pc24.Mul(pc24.Div(-1, float64(dy)), qy))), 0, 0,
		0, 0, 0x3f800000, 0,
		math.Float32bits(float32(pc24.Mul(float64(qx), .5))), math.Float32bits(float32(pc24.Mul(qy, .5))), 0, 0x3f800000,
	}
}
