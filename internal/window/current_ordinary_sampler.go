//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type CurrentOrdinarySamplerWords struct {
	Filter, Clamp      uint32
	Min, Mag, Mip      uint32
	AddressU, AddressV uint32
}

type CurrentOrdinarySampler struct {
	observed bool
	words    CurrentOrdinarySamplerWords
}

const ordinaryFilterCount = 7

type currentOrdinaryFilterWords struct {
	min, mag, mip uint32
}

type currentOrdinaryAddressWords struct {
	u, v uint32
}

type currentOrdinarySamplerProfile struct {
	attempted bool
	observed  bool
	filter    [ordinaryFilterCount]currentOrdinaryFilterWords
	address   [4]currentOrdinaryAddressWords
}

func (w *Window) initializeCurrentOrdinarySamplersForNewRenderer(observe func() (presentation.SourceDeviceCapabilities, error)) error {
	p := &w.textures.ordinarySamplers
	if p.attempted {
		return &nap.UnsupportedCurrent{Operation: "ordinary sampler translation was already initialized or refused on this renderer"}
	}
	p.attempted = true
	p.invalidate()
	caps, err := observe()
	if err != nil {
		return err
	}
	if err = caps.Validate(); err != nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary sampler initializer: " + err.Error()}
	}
	p.filter = [ordinaryFilterCount]currentOrdinaryFilterWords{
		{1, 1, 0}, {2, 2, 0}, {2, 2, 2},
		{1, 1, 1}, {1, 1, 2}, {2, 2, 1},

		{3, 3, 3},
	}
	p.address = [4]currentOrdinaryAddressWords{
		{3, 3}, {3, 1}, {1, 3}, {1, 1},
	}
	p.observed = true
	return nil
}

func (p *currentOrdinarySamplerProfile) invalidate() {
	p.observed = false
	p.filter = [ordinaryFilterCount]currentOrdinaryFilterWords{}
	p.address = [4]currentOrdinaryAddressWords{}
}

func (w *Window) CaptureCurrentOrdinarySampler(filter, clamp uint32) (CurrentOrdinarySampler, error) {
	if err := w.check(); err != nil {
		return CurrentOrdinarySampler{}, err
	}
	return w.textures.ordinarySamplers.capture(filter, clamp)
}

func (p *currentOrdinarySamplerProfile) capture(filter, clamp uint32) (CurrentOrdinarySampler, error) {
	if !p.observed {
		return CurrentOrdinarySampler{}, &nap.UnsupportedCurrent{Operation: "ordinary sampler translation lacks its reached renderer initializer"}
	}
	if filter >= uint32(len(p.filter)) {
		return CurrentOrdinarySampler{}, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("ordinary Filter %d is outside the source translation", filter)}
	}
	f := p.filter[filter]
	if clamp >= uint32(len(p.address)) {
		return CurrentOrdinarySampler{}, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("ordinary Clamp %d is outside the source translation", clamp)}
	}
	a := p.address[clamp]
	value := CurrentOrdinarySampler{observed: true, words: CurrentOrdinarySamplerWords{
		Filter: filter, Clamp: clamp, Min: f.min, Mag: f.mag, Mip: f.mip,
		AddressU: a.u, AddressV: a.v,
	}}
	if _, err := value.Snapshot(); err != nil {
		return CurrentOrdinarySampler{}, err
	}
	return value, nil
}

func (s CurrentOrdinarySampler) Snapshot() (CurrentOrdinarySamplerWords, error) {
	v := s.words
	if !s.observed || v.Filter >= ordinaryFilterCount || v.Clamp >= 4 {
		return CurrentOrdinarySamplerWords{}, &nap.UnsupportedCurrent{Operation: "ordinary sampler has no finite captured source input"}
	}
	if (v.Filter == 6) != (v.Min == 3 && v.Mag == 3 && v.Mip == 3) {
		return CurrentOrdinarySamplerWords{}, &nap.UnsupportedCurrent{Operation: "ordinary Map filter does not match the captured sampler words"}
	}
	if _, err := spatialFilterWords(v.Min, v.Mag, v.Mip); err != nil {
		return CurrentOrdinarySamplerWords{}, err
	}
	if (v.AddressU != 1 && v.AddressU != 3) || (v.AddressV != 1 && v.AddressV != 3) {
		return CurrentOrdinarySamplerWords{}, &nap.UnsupportedCurrent{Operation: "ordinary sampler address words are outside wrap/clamp"}
	}
	return v, nil
}

func (s CurrentOrdinarySampler) matchesMap(filter, clamp uint32) error {
	v, err := s.Snapshot()
	if err != nil {
		return err
	}
	if v.Filter != filter || v.Clamp != clamp {
		return &nap.UnsupportedCurrent{Operation: "ordinary sampler capture no longer matches its reached raw Map operands"}
	}
	return nil
}

func spatialFilterWords(min, mag, mip uint32) (string, error) {

	if min == 3 && mag == 3 && mip == 3 {
		return "filter_linear_mipmap", nil
	}
	if min != mag || (min != 1 && min != 2) || mip > 2 {
		return "", &nap.UnsupportedCurrent{Operation: "ordinary sampler MIN/MAG/MIP words have no qualified lowering"}
	}
	filter := "filter_nearest"
	if min == 2 {
		filter = "filter_linear"
	}
	if mip != 0 {
		filter += "_mipmap"
	}
	return filter, nil
}

func currentOrdinarySamplerWrap(v CurrentOrdinarySamplerWords) string {
	if v.AddressU == 3 && v.AddressV == 3 {
		return "repeat_disable"
	}
	return "repeat_enable"
}

func currentOrdinaryTextureUV(t nap.NIFTextureDescriptorRaw, sampler CurrentOrdinarySampler) (string, string, error) {
	if err := sampler.matchesMap(t.Filter, t.Clamp); err != nil {
		return "", "", err
	}
	v := sampler.words
	uv, transform, err := spatialReaderUVLayoutWords(v.AddressU, v.AddressV, true, "albedo_tex", "source", "UV")
	if err != nil {
		return "", "", err
	}
	if _, _, err = currentSpatialUVRows(t); err != nil {
		return "", "", err
	}
	return uv, transform, nil
}

func (part *spatialPart) spatialBaseMipShader(code string, tex cachedTexture, base *nap.NIFTextureDescriptorRaw) (string, error) {
	if part.sceneStage != nap.CurrentSkinStageUnknown {
		if part.currentSampler.observed {
			return "", &nap.UnsupportedCurrent{Operation: "scene Skin and ordinary sampler both claim BASE"}
		}
		return skinBaseMipShader(code, tex), nil
	}
	if !part.currentSampler.observed {
		return mipShader(code, tex, int(base.Filter)), nil
	}
	if err := part.currentSampler.matchesMap(base.Filter, base.Clamp); err != nil {
		return "", err
	}
	return currentOrdinaryMipShader(code, tex, part.currentSampler)
}

func currentOrdinaryMipShader(code string, tex cachedTexture, sampler CurrentOrdinarySampler) (string, error) {
	return currentOrdinaryMipLevels(code, len(tex.levels), tex.mipCount, sampler, "albedo_tex", "albedo")
}

func currentOrdinaryMipLevels(code string, extra int, mipCount uint32, sampler CurrentOrdinarySampler, name, prefix string) (string, error) {
	v, err := sampler.Snapshot()
	if err != nil {
		return "", err
	}
	if extra < 0 || mipCount == 0 || (extra != 0 && uint64(extra)+1 != uint64(mipCount)) {
		return "", &nap.UnsupportedCurrent{Operation: "ordinary sampler lacks its complete reached mip storage layout"}
	}
	axis := ""
	if mipCount > 1 && v.Mip != 0 && v.AddressU != v.AddressV {
		axis = "x"
		if v.AddressV == 3 {
			axis = "y"
		}

		edge := spatialTexelClamp(name, "0", "p", axis)
		_, fragment, ok := strings.Cut(code, "void fragment()")
		call := "texture(" + name + ","
		if ok && strings.Count(fragment, call) == 0 && strings.Contains(fragment, prefix+"_authored(") &&
			strings.Contains(code, "vec4 "+prefix+"_at_mip(int n, vec2 uv){") && strings.Contains(code, "uv."+axis+"=clamp(") {

			return code, nil
		}
		if !ok || strings.Count(fragment, call) != 1 || strings.Count(code, edge) != 1 {
			return "", &nap.UnsupportedCurrent{Operation: "ordinary mixed-axis mip requires one retained BASE reader"}
		}
		code = strings.Replace(code, edge, "", 1)
	}
	return spatialMipLevelsWords(code, extra, mipCount, currentOrdinaryFilterWords{v.Min, v.Mag, v.Mip}, name, prefix, currentOrdinarySamplerWrap(v), axis), nil
}

func currentObservedBaseSampler(input nap.CurrentOrdinaryBaseSamplerInput, base nap.NIFTextureDescriptorRaw) (CurrentOrdinarySampler, error) {
	captured := CurrentOrdinarySampler{observed: true, words: CurrentOrdinarySamplerWords(input)}
	if err := captured.matchesMap(base.Filter, base.Clamp); err != nil {
		return CurrentOrdinarySampler{}, err
	}
	return captured, nil
}

func (part *spatialPart) observedBaseSampler() *CurrentOrdinarySampler {
	if part.currentSampler.observed {
		return &part.currentSampler
	}
	return nil
}
