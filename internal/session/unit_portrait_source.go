//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_portrait_source.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type privateUnitPortraitCall struct {
	host                 *services
	provider             gamecore.Provider
	registry             *privateSceneRegistry
	art                  unsafe.Pointer
	domain               int32
	phase                string
	background, prepared bool
	construction         gfc.UnitPortraitConstruction
}

func capturePrivateLiveUnitPortrait(p gamecore.Provider, h *services, owner, id int32) (out gfc.UnitPortrait, err error) {
	var source C.x5_live_unit_portrait_source
	var failure C.x5_failure
	if C.x5_live_unit_portrait_source_v1(p.Handle, p.Base, C.int32_t(owner), C.int32_t(id), &source, &failure) == 0 {
		return out, errors.New(C.GoString(&failure.text[0]))
	}
	if err = Check(p); err != nil {
		return out, err
	}
	out.Owner, out.ID, out.Era, out.UnitType = owner, id, int32(source.era), int32(source.unit)
	out.Invocation = newUnitPortraitInvocation(p, h, source.art, int32(source.domain))
	return out, nil
}

func capturePrivateUnitTypePortrait(p gamecore.Provider, h *services, unit int32) (out gfc.UnitPortrait, err error) {
	var source C.x5_unit_portrait_source
	var failure C.x5_failure
	if C.x5_unit_portrait_source_v1(p.Handle, p.Base, C.int32_t(unit), &source, &failure) == 0 {
		return out, errors.New(C.GoString(&failure.text[0]))
	}
	if err = Check(p); err != nil {
		return out, err
	}
	out.TypeOnly, out.Owner, out.ID, out.UnitType = true, int32(source.art_player), -1, unit
	out.Invocation = newUnitPortraitInvocation(p, h, source.art, int32(source.domain))
	return out, nil
}

func newUnitPortraitInvocation(p gamecore.Provider, h *services, art unsafe.Pointer, domain int32) *gfc.UnitPortraitInvocation {
	call := &privateUnitPortraitCall{host: h, provider: p, registry: h.privateScenes,
		art: art, domain: domain, phase: "selected unit ArtInfo"}
	return gfc.NewUnitPortraitInvocation(call.prefix, call.shadow)
}

func (c *privateUnitPortraitCall) check() error {
	if c == nil || c.host == nil || c.registry == nil {
		return errors.New("UnitPortrait has no actual SDK owner")
	}
	h, err := postMenuOwner(c.provider)
	if err != nil {
		return err
	}
	if h != c.host || h.privateScenes != c.registry || c.registry.closed {
		return errors.New("UnitPortrait ArtInfo borrow left its original session owner")
	}
	if c.art == nil {
		return errors.New("UnitPortrait selected a NULL CvArtInfoUnit")
	}
	return nil
}

func (c *privateUnitPortraitCall) text(operation C.int, phase string) (string, error) {
	c.phase = phase
	if err := c.check(); err != nil {
		return "", err
	}
	var raw *C.char
	var failure C.x5_failure
	if C.x5_unit_portrait_string_v1(c.provider.Handle, c.provider.Base, c.art, operation, &raw, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	if err := c.check(); err != nil {
		return "", err
	}
	return c.host.codePage.Decode([]byte(C.GoString(raw)))
}
func (c *privateUnitPortraitCall) scalar(operation C.int, phase string) (float32, error) {
	c.phase = phase
	if err := c.check(); err != nil {
		return 0, err
	}
	var value C.float
	var failure C.x5_failure
	if C.x5_unit_portrait_scalar_v1(c.provider.Handle, c.provider.Base, c.art, operation, &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), c.check()
}
func (c *privateUnitPortraitCall) flag(operation C.int, phase string) (bool, error) {
	c.phase = phase
	if err := c.check(); err != nil {
		return false, err
	}
	var value C.int
	var failure C.x5_failure
	if C.x5_unit_portrait_flag_v1(c.provider.Handle, c.provider.Base, c.art, operation, &value, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return value != 0, c.check()
}
func (c *privateUnitPortraitCall) KFM() (string, error) {
	return c.text(C.X5_UNIT_SOURCE_KFM, "unit portrait: KFM")
}
func (c *privateUnitPortraitCall) ShaderNIF() (string, error) {
	return c.text(C.X5_UNIT_SOURCE_SHADER_NIF, "unit portrait: shader model")
}
func (c *privateUnitPortraitCall) NIF() (string, error) {
	return c.text(C.X5_UNIT_SOURCE_NIF, "unit portrait: model")
}
func (c *privateUnitPortraitCall) ActAsLand() (bool, error) {
	return c.flag(C.X5_UNIT_SOURCE_ACT_AS_LAND, "unit portrait: act as land")
}
func (c *privateUnitPortraitCall) ActAsAir() (bool, error) {
	return c.flag(C.X5_UNIT_SOURCE_ACT_AS_AIR, "unit portrait: act as air")
}
func (c *privateUnitPortraitCall) Scale() (float32, error) {
	return c.scalar(C.X5_UNIT_SOURCE_SCALE, "unit portrait: scale")
}
func (c *privateUnitPortraitCall) InterfaceScale() (float32, error) {
	return c.scalar(C.X5_UNIT_SOURCE_INTERFACE_SCALE, "unit portrait: interface scale")
}
func (c *privateUnitPortraitCall) ShadowScale() (float32, error) {
	return c.scalar(C.X5_UNIT_SOURCE_SHADOW_SCALE, "unit portrait: shadow scale")
}
func (c *privateUnitPortraitCall) ShadowNIF() (string, error) {
	return c.text(C.X5_UNIT_SOURCE_SHADOW_NIF, "unit portrait: shadow model")
}

func (c *privateUnitPortraitCall) useShader() (bool, error) {
	c.phase = "unit portrait: select shader"
	if err := c.check(); err != nil {
		return false, err
	}
	if c.registry.applicationWorld {

		if !c.host.render.live {
			return false, errors.New("unit preview outlived its WORLD renderer")
		}
		return c.host.render.plotShaders, nil
	}
	device, ok := c.registry.renderer.(presentation.PrivateLeaderheadDevice)
	if !ok {
		return false, &nap.UnsupportedCurrent{Operation: "unit portrait: missing shader capability query"}
	}
	vertex, pixel, err := device.PrivateLeaderheadShaderVersions()
	if err != nil {
		return false, err
	}
	return unitPortraitShaderVersion(vertex, pixel), c.check()
}
func (c *privateUnitPortraitCall) prefix(background bool, scale float32) (gfc.UnitPortraitConstruction, error) {
	c.background = background
	var err error
	c.construction, err = preparePrivateUnitPortrait(c, c.useShader, c.domain, background, scale)
	if err != nil {
		return c.construction, fmt.Errorf("UnitPortrait %s: %w", c.phase, err)
	}
	c.prepared = true
	c.phase = "unit portrait: ready to construct portrait"
	return c.construction, nil
}
func (c *privateUnitPortraitCall) shadow() (gfc.UnitPortraitShadow, error) {
	if err := c.check(); err != nil {
		return gfc.UnitPortraitShadow{}, err
	}
	if !c.prepared {
		return gfc.UnitPortraitShadow{}, errors.New("UnitPortrait shadow preceded its prepared source prefix")
	}
	out, err := privateUnitPortraitShadow(c, c.background, c.construction.Show)
	if err != nil {
		return out, fmt.Errorf("UnitPortrait %s: %w", c.phase, err)
	}
	return out, nil
}
