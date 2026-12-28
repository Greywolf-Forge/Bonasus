//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var forwardMipSamplerDeclaration = regexp.MustCompile(`\buniform sampler2D ([A-Za-z_][A-Za-z0-9_]*):([^;]+);`)

var forwardMipFunctionDeclaration = regexp.MustCompile(`\b(?:void|bool|int|uint|float|[biu]?vec[234]|mat[234])[ \t\r\n]+([A-Za-z_][A-Za-z0-9_]*)[ \t\r\n]*\(`)

type forwardMipSampler struct {
	name, hints string
}

type forwardMipFamily struct {
	prefix string
	levels map[int]string
}

func forwardMipSamplerState(hints string) (color, within, wrap string, ok bool) {
	items := strings.Split(hints, ",")
	if len(items) == 3 && items[0] == "source_color" {
		color, items = "source_color,", items[1:]
	}
	if len(items) != 2 || items[1] != "repeat_enable" && items[1] != "repeat_disable" {
		return "", "", "", false
	}
	switch items[0] {
	case "filter_nearest", "filter_nearest_mipmap":
		within = "filter_nearest"
	case "filter_linear", "filter_linear_mipmap":
		within = "filter_linear"
	default:
		return "", "", "", false
	}
	return color, within, items[1], true
}

func admitForwardSpatialMipPrograms(code string) error {
	fail := func(why string) error {
		return fmt.Errorf("Forward+ authored mip program: %s", why)
	}
	if !strings.Contains(code, "_mip_") {
		return nil
	}
	var samplers []forwardMipSampler
	var families []*forwardMipFamily
	byPrefix := map[string]*forwardMipFamily{}
	names := map[string]bool{}
	for _, match := range forwardMipSamplerDeclaration.FindAllStringSubmatch(code, -1) {
		name, hints := match[1], match[2]
		if names[name] {
			return fail("duplicate sampler " + name)
		}
		names[name] = true
		at := strings.LastIndex(name, "_mip_")
		if at < 0 {
			samplers = append(samplers, forwardMipSampler{name, hints})
			continue
		}
		prefix, ordinal := name[:at], name[at+5:]
		n, err := strconv.Atoi(ordinal)
		if err != nil || n < 1 || strconv.Itoa(n) != ordinal || prefix == "" ||
			strings.Contains(prefix, "_mip_") || strings.HasSuffix(prefix, "_authored") || strings.HasSuffix(prefix, "_at_mip") {
			return fail("invalid authored-level name " + name)
		}
		family := byPrefix[prefix]
		if family == nil {
			family = &forwardMipFamily{prefix: prefix, levels: map[int]string{}}
			byPrefix[prefix] = family
			families = append(families, family)
		}
		family.levels[n] = hints
	}
	if len(families) == 0 {
		return fail("no complete common lowering")
	}
	remaining := code
	usedBase := map[string]bool{}
	for _, family := range families {
		extra := len(family.levels)
		hints, ok := family.levels[1]
		if !ok {
			return fail("missing first authored level for " + family.prefix)
		}
		for level := 1; level <= extra; level++ {
			if family.levels[level] != hints {
				return fail("noncontiguous or inconsistent authored levels for " + family.prefix)
			}
		}
		color, within, wrap, ok := forwardMipSamplerState(hints)
		if !ok || hints != color+within+","+wrap {
			return fail("noncanonical level sampler for " + family.prefix)
		}
		var base *forwardMipSampler
		axis := ""
		head := "vec4 " + family.prefix + "_at_mip(int n, vec2 uv){if(n<=0)"
		_, first, found := strings.Cut(code, head)
		if !found {
			return fail("missing dispatcher for " + family.prefix)
		}
		for i := range samplers {
			candidate := &samplers[i]
			fetch := "return textureLod(" + candidate.name + ",uv,0.);"
			if !strings.HasPrefix(first, fetch) {

				if wrap != "repeat_enable" || candidate.hints != color+within+"_mipmap,"+wrap {
					continue
				}
				switch {
				case strings.HasPrefix(first, "{"+spatialTexelClamp(candidate.name, "0", "uv", "x")+fetch+"}"):
					axis = "x"
				case strings.HasPrefix(first, "{"+spatialTexelClamp(candidate.name, "0", "uv", "y")+fetch+"}"):
					axis = "y"
				default:
					continue
				}
			}
			if base != nil || usedBase[candidate.name] {
				return fail("ambiguous base sampler for " + family.prefix)
			}
			base = candidate
		}
		if base == nil {
			return fail("missing base sampler/dispatcher for " + family.prefix)
		}
		baseColor, baseWithin, baseWrap, ok := forwardMipSamplerState(base.hints)
		if !ok || baseColor != color || baseWithin != within || baseWrap != wrap {
			return fail("base and authored-level sampler states differ for " + family.prefix)
		}

		before := "shader_type spatial;uniform sampler2D " + base.name + ":" + base.hints + ";"
		stub := before + "void fragment(){vec4 v=texture(" + base.name + ",UV);}"
		var block string
		matches := 0
		match := func(lowered string) {
			suffix, _, found := strings.Cut(strings.TrimPrefix(lowered, before), "void fragment()")
			if found && suffix != "" && strings.Count(code, suffix) == 1 {
				block = suffix
				matches++
			}
		}
		if axis == "" {
			for filter := 0; filter <= 5; filter++ {
				match(spatialMipLevels(stub, extra, 0, filter, base.name, family.prefix, wrap))
			}
		} else {

			sample := uint32(2)
			if within == "filter_nearest" {
				sample = 1
			}
			for _, mip := range []uint32{1, 2} {
				words := currentOrdinaryFilterWords{min: sample, mag: sample, mip: mip}
				match(spatialMipLevelsWords(stub, extra, 0, words, base.name, family.prefix, wrap, axis))
			}
		}
		if matches != 1 {
			return fail("dispatcher/filter body differs from common lowering for " + family.prefix)
		}
		remaining = strings.Replace(remaining, block, "", 1)
		usedBase[base.name] = true
	}
	if strings.Contains(remaining, "_mip_") {
		return fail("unbound level identifier outside complete common lowering")
	}
	beforeFragment, fragment, found := strings.Cut(remaining, "void fragment()")
	if !found || strings.Contains(fragment, "void fragment()") {
		return fail("missing or duplicate fragment entry")
	}
	functions := map[string]int{}
	for _, declaration := range forwardMipFunctionDeclaration.FindAllStringSubmatch(code, -1) {
		functions[declaration[1]]++
	}
	for _, family := range families {
		dispatch, authored := family.prefix+"_at_mip", family.prefix+"_authored"
		if functions[dispatch] != 1 || functions[authored] != 1 {
			return fail("duplicate or aliased helper definition for " + family.prefix)
		}
		if strings.Contains(remaining, dispatch) || strings.Contains(beforeFragment, authored) ||
			!strings.Contains(fragment, authored+"(") {
			return fail("aliased helper or missing fragment consumer for " + family.prefix)
		}
	}
	return nil
}
