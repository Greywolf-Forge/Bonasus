//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type cityBillboardTextureCall struct {
	population nap.CurrentAVReference
	property   nap.CurrentPropertyReference
	texturing  *nap.NIFTexturingPropertyRaw
	source     nap.CurrentSourceTextureReference
}

func (b *cityBillboardRuntime) refreshTextures(force bool, star func() (bool, error), artPath func(string) (string, error), assets *nap.CurrentAssets) (err error) {
	if b == nil || !b.setupEntered {
		return errors.New("City Billboard texture refresh lacks its reached owner")
	}
	if b.failure != nil {
		return b.failure
	}
	if b.textureCall != nil {
		return errors.New("City Billboard texture refresh has a stopped caller")
	}
	call := new(cityBillboardTextureCall)
	b.textureCall = call
	defer func() {
		if err != nil {
			err = b.fail(err)
		} else {
			b.textureCall = nil
		}
	}()

	call.population, err = b.artwork.Borrow().FindPlotObject("CityPopulation")
	if err != nil {
		return err
	}
	if star == nil {
		return errors.New("City Billboard texture refresh lacks isStarCity")
	}
	capital, err := star()
	if err != nil {
		return err
	}
	palette := "CAPITAL"
	if !(capital && (b.starCity == 0 || force)) {
		capital, err = star()
		if err != nil {
			return err
		}
		if capital || (b.starCity != 1 && !force) {
			return nil
		}
		palette = "REGULAR"
		b.starCity = 0
	} else {
		b.starCity = 1
	}
	call.property, err = call.population.LocalPropertyTypeReference(8)
	if err != nil {
		return err
	}
	if call.property.IsNull() {
		return nil
	}
	call.texturing, err = call.property.Texturing()
	if err != nil {
		return err
	}
	acquire := func(tag string) error {
		if artPath == nil {
			return errors.New("City Billboard texture lacks fresh InterfaceArt getter")
		}
		path, e := artPath(tag)
		if e != nil {
			return e
		}
		if assets == nil {
			return errors.New("City Billboard texture lacks its existing asset manager")
		}
		call.source, e = assets.AcquireFileSourceTexture(path, nil, 0)
		return e
	}
	if err = acquire("INTERFACE_CITY_BAR_" + palette + "_TEXTURE"); err != nil {
		return err
	}
	if err = call.texturing.SetCurrentBaseTexture(call.source); err != nil {
		return err
	}
	tree, population, err := call.population.Resolve()
	if err != nil {
		return err
	}
	if err = tree.PrepareUnitProperties(population); err != nil {
		return err
	}
	if err = call.population.Update(0, true); err != nil {
		return err
	}
	if err = acquire("INTERFACE_CITY_BAR_" + palette + "_GLOW"); err != nil {
		return err
	}

	call.property, err = b.glow.Borrow().LocalPropertyTypeReference(8)
	if err != nil {
		return err
	}
	call.texturing, err = call.property.Texturing()
	if err != nil {
		return err
	}
	return call.texturing.SetCurrentBaseTexture(call.source)
}
