//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"flag"
	"fmt"

	"bonasusx5/internal/fxcontract"
)

func worldWaterFlags(f *flag.FlagSet) *waterFlags {
	var opt waterFlags
	f.StringVar(&opt.directory, "water-assets", "", "optional Assets directory for projected WORLD water")
	f.StringVar(&opt.quality, "water-quality", string(fxcontract.WaterHigh), "projected water quality (high, medium, low)")
	f.StringVar(&opt.fallback, "water-fallback", fxcontract.FallbackReject, "policy for unsupported projected water (reject, bts319)")
	return &opt
}

func (opt waterFlags) validate(f *flag.FlagSet, graphics bool) error {
	if opt.directory == "" {
		if flagSetExplicitly(f, "water-assets") || flagSetExplicitly(f, "water-quality") || flagSetExplicitly(f, "water-fallback") {
			return errors.New("water options require a nonempty --water-assets directory")
		}
		return nil
	}
	if !graphics {
		return errors.New("--water-assets requires --sdk-graphics or --initial-scene")
	}
	switch fxcontract.WaterQuality(opt.quality) {
	case fxcontract.WaterHigh, fxcontract.WaterMedium, fxcontract.WaterLow:
	default:
		return fmt.Errorf("unknown --water-quality %q", opt.quality)
	}
	if opt.fallback != fxcontract.FallbackReject && opt.fallback != fxcontract.FallbackBTS319 {
		return fmt.Errorf("unknown --water-fallback %q", opt.fallback)
	}
	return nil
}
