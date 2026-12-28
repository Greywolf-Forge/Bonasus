// SPDX-License-Identifier: MIT

package fxcontract

import (
	"fmt"
	"math"
)

const (
	WaterBTS319              = "x5.water.bts319"
	WaterColonization        = "x5.water.colonization"
	WaterVersion      uint32 = 1
	FallbackBTS319           = "bts319"
	FallbackReject           = "reject"
)

type WaterDeclaration struct {
	Capability string
	Version    uint32
	Fallback   string
}

type WaterQuality string

const (
	WaterHigh   WaterQuality = "high"
	WaterMedium WaterQuality = "medium"
	WaterLow    WaterQuality = "low"
)

type WaterContext struct {
	Quality      WaterQuality
	WrapX, WrapY bool
}

type WaterCapabilities struct {
	SceneColorPair, Cubemap, IndependentSelection, ClipPlanes bool
	SRGBSamplerRead, ExplicitGammaOutput                      bool
	MaxTextureSize                                            uint32
}

type WaterPlan struct {
	Capability     string
	Version        uint32
	TargetSide     uint32
	FallbackReason string
}

func PlanWater(d WaterDeclaration, c WaterContext, b WaterCapabilities) (WaterPlan, error) {
	stock := WaterPlan{Capability: WaterBTS319, Version: WaterVersion}
	if d == (WaterDeclaration{}) {
		return stock, nil
	}
	if d.Capability != WaterBTS319 && d.Capability != WaterColonization {
		return WaterPlan{}, fmt.Errorf("unknown water capability %q", d.Capability)
	}
	if d.Version != WaterVersion {
		return WaterPlan{}, fmt.Errorf("unsupported %s version %d", d.Capability, d.Version)
	}
	if d.Capability == WaterBTS319 {
		if d.Fallback != "" {
			return WaterPlan{}, fmt.Errorf("BTS water does not accept an extension fallback")
		}
		return stock, nil
	}
	if d.Fallback != FallbackBTS319 && d.Fallback != FallbackReject {
		return WaterPlan{}, fmt.Errorf("Colonization water needs an explicit known fallback, got %q", d.Fallback)
	}
	var side uint32
	switch c.Quality {
	case WaterHigh:
		side = 512
	case WaterMedium:
		side = 256
	case WaterLow:
	default:
		return WaterPlan{}, fmt.Errorf("unknown Colonization water quality %q", c.Quality)
	}
	fallback := func(reason string) (WaterPlan, error) {
		if d.Fallback == FallbackReject {
			return WaterPlan{}, fmt.Errorf("Colonization water unavailable: %s", reason)
		}
		stock.FallbackReason = reason
		return stock, nil
	}
	if side == 0 {
		return fallback("low quality excludes the full source technique")
	}
	if c.WrapY {
		return fallback("vertical wrapping is not supported by this full-water profile")
	}
	for _, f := range []struct {
		name string
		ok   bool
	}{
		{"scene-color-pair", b.SceneColorPair}, {"cubemap", b.Cubemap},
		{"independent-capture-selection", b.IndependentSelection}, {"clip-planes", b.ClipPlanes},
		{"srgb-sampler-read", b.SRGBSamplerRead}, {"explicit-gamma-output", b.ExplicitGammaOutput},
	} {
		if !f.ok {
			return fallback("missing backend capability " + f.name)
		}
	}
	if b.MaxTextureSize < side {
		return fallback(fmt.Sprintf("target side %d exceeds probed limit %d", side, b.MaxTextureSize))
	}
	return WaterPlan{Capability: WaterColonization, Version: WaterVersion, TargetSide: side}, nil
}

type WaterSampler struct {
	Role, Dimension, Address, MipFilter string
	SRGBRead                            bool
}

func WaterSamplers(plan WaterPlan) ([]WaterSampler, error) {
	if err := validatePlan(plan); err != nil {
		return nil, err
	}
	if plan.Capability == WaterBTS319 {
		return []WaterSampler{
			{"base", "2d", "wrap", "linear", false},
			{"coast", "2d", "wrap", "none", false},
			{"visibility", "2d", "wrap", "linear", false},
		}, nil
	}
	return []WaterSampler{
		{"normal", "2d", "wrap", "linear", false},
		{"coast", "2d", "wrap", "none", false},
		{"visibility", "2d", "wrap", "linear", true},
		{"grid", "2d", "wrap", "linear", false},
		{"environment", "cube", "clamp", "linear", true},
		{"reflection", "2d", "clamp", "none", true},
		{"refraction", "2d", "clamp", "none", true},
	}, nil
}

const (
	CaptureReflection  = "reflection"
	CaptureRefraction  = "refraction"
	CaptureRGBA8       = "rgba8-unorm"
	ReflectionCoverage = "object-coverage"
	RefractionAlpha    = "composited-alpha"

	WaterProjection     = "civ4-z-up-row-vector-world-to-texture"
	ReflectionSelection = "colonization-reflection-v1"
	RefractionSelection = "colonization-refraction-v1"
)

type WaterFrameStamp struct {
	Owner                                              string
	SceneGeneration, SceneRevision, ResourceGeneration uint64
	View, CameraRevision, Frame                        uint64
	Viewer                                             int32
}

type WaterCapture struct {
	Role, Resource, Format, Alpha, Selection, Projection string
	Stamp                                                WaterFrameStamp
	Width, Height, MipLevels                             uint32
	Completed, VisibilityFiltered, WaterExcluded         bool
	Sequence                                             uint64
	WorldToTexture                                       [16]float64
}

func validatePlan(p WaterPlan) error {
	if p.Version != WaterVersion {
		return fmt.Errorf("unsupported water plan version %d", p.Version)
	}
	switch p.Capability {
	case WaterBTS319:
		if p.TargetSide != 0 {
			return fmt.Errorf("BTS water must not depend on capture targets")
		}
	case WaterColonization:
		if p.TargetSide != 512 && p.TargetSide != 256 {
			return fmt.Errorf("unqualified Colonization v1 target side %d", p.TargetSide)
		}
		if p.FallbackReason != "" {
			return fmt.Errorf("full water plan cannot also be a fallback")
		}
	default:
		return fmt.Errorf("unknown water plan capability %q", p.Capability)
	}
	return nil
}

func ValidateWaterFrame(plan WaterPlan, expected WaterFrameStamp, reflection, refraction *WaterCapture) error {
	if err := validatePlan(plan); err != nil {
		return err
	}
	if plan.Capability == WaterBTS319 {
		if reflection != nil || refraction != nil {
			return fmt.Errorf("BTS water consumes no scene capture pair")
		}
		return nil
	}
	if expected.Owner == "" {
		return fmt.Errorf("water capture owner is missing")
	}
	if reflection == nil || refraction == nil {
		return fmt.Errorf("full water requires both reflection and refraction")
	}
	for i, x := range []*WaterCapture{reflection, refraction} {
		role, alpha, selection := CaptureReflection, ReflectionCoverage, ReflectionSelection
		if i == 1 {
			role, alpha, selection = CaptureRefraction, RefractionAlpha, RefractionSelection
		}
		if x.Role != role {
			return fmt.Errorf("capture %d: expected role %s, got %q", i, role, x.Role)
		}
		if x.Resource == "" {
			return fmt.Errorf("%s resource is missing", role)
		}
		if x.Stamp != expected {
			return fmt.Errorf("%s has stale or foreign scene/view/resource/visibility stamp", role)
		}
		if !x.Completed {
			return fmt.Errorf("%s has no completed capture", role)
		}
		if !x.VisibilityFiltered || !x.WaterExcluded {
			return fmt.Errorf("%s requires viewer filtering and exclusion of the consuming water", role)
		}
		if x.Selection != selection {
			return fmt.Errorf("%s selection contract %q is unsupported", role, x.Selection)
		}
		if x.Format != CaptureRGBA8 || x.Alpha != alpha {
			return fmt.Errorf("%s color/alpha contract is unsupported", role)
		}
		if x.Width != plan.TargetSide || x.Height != plan.TargetSide || x.MipLevels != 1 {
			return fmt.Errorf("%s target dimensions or mip count do not match the plan", role)
		}
		if x.Projection != WaterProjection {
			return fmt.Errorf("%s projection convention %q is unsupported", role, x.Projection)
		}
		for _, v := range x.WorldToTexture {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("%s projection contains a nonfinite value", role)
			}
		}
		if x.WorldToTexture[3] == 0 && x.WorldToTexture[7] == 0 && x.WorldToTexture[11] == 0 && x.WorldToTexture[15] == 0 {
			return fmt.Errorf("%s projection has identically zero W", role)
		}
	}
	if reflection.Resource == refraction.Resource {
		return fmt.Errorf("reflection and refraction must have distinct resources")
	}
	if reflection.Sequence >= refraction.Sequence {
		return fmt.Errorf("capture completion order must be reflection before refraction")
	}
	return nil
}
