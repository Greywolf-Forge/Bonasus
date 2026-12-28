//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type cityBillboardRuntime struct {
	fields   presentation.UnitEntityFields
	common58 float32
	common5C int32
	sdkCity  uintptr
	model    cityModelRoot
	entityModelMetadata
	artwork                      nap.CurrentAVSlot
	artAcquisition               *nap.CurrentAsset
	markers                      [6]nap.CurrentAVReference
	productionSymbol, glow, base nap.CurrentAVSlot
	transform, billboard         nap.CurrentAVSlot
	positionCall                 *cityBillboardPositionCall
	generatedCall                *cityBillboardGeneratedCall
	food, production             cityEmbeddedMeter
	meterColors                  *cityMeterColors
	spatialOwner                 *presentation.EntitySpatialOwner
	spatial                      *presentation.EntitySpatialEntry
	constructed, setupEntered    bool
	failure                      error

	nameText, populationText, productionText, iconsText *gfc.FFontText
	nameGFC, productionGFC                              *gfc.GFCText
	textCall                                            *cityBillboardTextCall
	textureCall                                         *cityBillboardTextureCall
	starCity                                            uint8
	terminalPhase                                       uint8
	commonAlpha                                         nap.CurrentEntityAlphaState
	commonWrapper                                       *presentation.CurrentAnimationWrapper
	removeFailure                                       error
	retired                                             bool
}

func (b *cityBillboardRuntime) fail(err error) error {
	if b.failure == nil {
		b.failure = err
	}
	return b.failure
}

func (b *cityBillboardRuntime) construct(registry *[]*cityBillboardRuntime) error {
	if b == nil || registry == nil || b.constructed || b.sdkCity != 0 {
		return errors.New("Billboard constructor lacks its fresh allocation/list owner")
	}
	if b.failure != nil {
		return b.failure
	}
	b.fields = presentation.NewUnitEntityFields()
	b.common58, b.common5C = 1, -1
	b.starCity = 0

	*registry = append(*registry, b)
	b.fields.Flags |= 0x20
	b.constructed = true
	return nil
}

func (b *cityBillboardRuntime) beginSetup() (bool, error) {
	if b == nil || !b.constructed || b.sdkCity == 0 {
		return false, errors.New("Billboard Setup lacks its completed owner and borrowed CvCity")
	}
	if b.failure != nil {
		return false, b.failure
	}
	if b.fields.Flags&1 != 0 {
		return false, nil
	}
	b.fields.Flags |= 5
	b.setupEntered = true
	return true, nil
}

func (b *cityBillboardRuntime) acquireArtwork(selectPath func() (string, error), assets *nap.CurrentAssets) error {
	if b == nil || !b.setupEntered || selectPath == nil || assets == nil {
		return errors.New("Billboard artwork lacks its reached caller/assets")
	}
	if b.failure != nil {
		return b.failure
	}
	path, err := selectPath()
	if err != nil {
		return b.fail(err)
	}
	b.artAcquisition, err = assets.Acquire(path, 0x22)
	if err != nil {
		return b.fail(err)
	}
	if b.artAcquisition == nil || b.artAcquisition.Origin == nil {
		return b.fail(errors.New("Billboard Acquire returned no physical import"))
	}
	root, err := b.artAcquisition.RootReference()
	if err != nil {
		return b.fail(err)
	}
	if err = b.artwork.Set(root); err != nil {
		return b.fail(err)
	}
	if err = b.artAcquisition.ReleaseRoot(); err != nil {
		return b.fail(err)
	}
	return b.findArtworkMarkers(selectPath)
}

func (b *cityBillboardRuntime) findArtworkMarkers(selectPath func() (string, error)) error {
	names := presentation.CityMarkerNames()
	order := []int{
		presentation.CityPopulationShape, presentation.CityNameMarker,
		presentation.CityProductionMarker, presentation.CityPopulationMarker,
		presentation.CityIconsMarker, presentation.CityProgressRoot,
		presentation.CityProductionShape, presentation.CityGlowShape,
		presentation.CityBackgroundShape,
	}
	missing := false
	for _, kind := range order {

		tree, root, err := b.artwork.Borrow().Resolve()
		if err != nil {
			return b.fail(err)
		}
		var ref nap.CurrentAVReference
		if object := tree.Find(root, names[kind]); object >= 0 {
			ref, err = tree.AVReference(object)
			if err != nil {
				return b.fail(err)
			}
		} else {
			missing = true
		}
		switch kind {
		case presentation.CityProductionShape:
			err = b.productionSymbol.Set(ref)
		case presentation.CityGlowShape:
			err = b.glow.Set(ref)
		case presentation.CityBackgroundShape:
			err = b.base.Set(ref)
		default:
			b.markers[kind] = ref
		}
		if err != nil {
			return b.fail(err)
		}
	}
	if missing {

		path, err := selectPath()
		if err != nil {
			return b.fail(err)
		}
		return b.fail(&nap.UnsupportedCurrent{Operation: fmt.Sprintf("city label has no marker for %q", path)})
	}
	return nil
}

type cityBillboardPositionCall struct {
	spacing [2]float32
	point   [3]float32
}

func (p *cityBillboardPositionCall) storeY(value float32) {
	p.point[1] = float32(pc24.Add(float64(value), pc24.Mul(.5, float64(p.spacing[1]))))
}

func (p *cityBillboardPositionCall) storeX(value float32) {
	p.point[0] = float32(pc24.Sub(float64(value), pc24.Mul(.5, float64(p.spacing[0]))))
}

func (b *cityBillboardRuntime) capturePlotPoint(spacing [2]float32, y, x func() (float32, error)) ([3]float32, error) {
	if b == nil || !b.setupEntered || y == nil || x == nil || b.positionCall != nil {
		return [3]float32{}, errors.New("Billboard position lacks its fresh reached caller")
	}
	if b.failure != nil {
		return [3]float32{}, b.failure
	}
	b.positionCall = &cityBillboardPositionCall{spacing: spacing}
	value, err := y()
	if err != nil {
		return [3]float32{}, b.fail(err)
	}
	b.positionCall.storeY(value)
	value, err = x()
	if err != nil {
		return [3]float32{}, b.fail(err)
	}
	b.positionCall.storeX(value)
	return b.positionCall.point, nil
}
