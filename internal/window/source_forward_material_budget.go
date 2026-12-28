//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strconv"
	"strings"
	"text/scanner"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type forwardMaterialBudget struct {
	sampledImages uint64
	uniformBytes  uint64
}

type forwardMaterialLexer struct {
	scanner scanner.Scanner
	token   rune
	err     error
}

func (l *forwardMaterialLexer) next() {
	l.token = l.scanner.Scan()
	if l.token == '#' && l.err == nil {
		l.err = fmt.Errorf("Forward+ material preprocessor directives are outside the qualified declaration profile")
	}
}

func (l *forwardMaterialLexer) text() string { return l.scanner.TokenText() }

func (l *forwardMaterialLexer) failure(why string) error {
	if l.err != nil {
		return l.err
	}
	return fmt.Errorf("Forward+ material declaration at %s: %s", l.scanner.Position, why)
}

func (l *forwardMaterialLexer) declarationTail() error {
	if l.token == ';' {
		l.next()
		return l.err
	}
	hint := l.token == ':'
	if !hint && l.token != '=' {
		return l.failure("expected a hint, default or semicolon")
	}
	assigned := l.token == '='
	expectHint := hint
	l.next()
	var stack []rune
	for l.token != scanner.EOF {
		if l.err != nil {
			return l.err
		}
		switch l.token {
		case ';':
			if hint && !assigned && expectHint {
				return l.failure("missing uniform hint")
			}
			if len(stack) != 0 {
				return l.failure("unterminated uniform default or hint")
			}
			l.next()
			return l.err
		case '(', '[', '{':
			if len(stack) == 0 && hint && !assigned && (expectHint || l.token != '(') {
				return l.failure("unqualified uniform hint arguments")
			}
			stack = append(stack, l.token)
		case ')', ']', '}':
			if len(stack) == 0 {
				return l.failure("unbalanced uniform default or hint")
			}
			open := stack[len(stack)-1]
			if open == '(' && l.token != ')' || open == '[' && l.token != ']' || open == '{' && l.token != '}' {
				return l.failure("mismatched uniform default or hint delimiter")
			}
			stack = stack[:len(stack)-1]
		case '=':
			if len(stack) == 0 {
				if assigned || expectHint {
					return l.failure("multiple assignments or missing uniform hint")
				}
				assigned = true
			}
		case ',':
			if len(stack) == 0 {
				if !hint || assigned || expectHint {
					return l.failure("multiple uniform declarators or empty hints are unqualified")
				}
				expectHint = true
			}
		case scanner.Ident:
			if len(stack) == 0 && hint && !assigned {
				if !expectHint || !forwardMaterialHint(l.text()) {
					return l.failure("unqualified uniform hint " + l.text())
				}
				expectHint = false
			}
			if l.text() == "uniform" || l.text() == "global" || l.text() == "instance" {
				return l.failure("unexpected declaration inside uniform tail")
			}
		default:
			if len(stack) == 0 && hint && !assigned {
				return l.failure("unexpected token in uniform hint")
			}
		}
		l.next()
	}
	return l.failure("unterminated uniform declaration")
}

func spatialForwardMaterialBudget(code string) (forwardMaterialBudget, error) {
	var zero forwardMaterialBudget
	l := forwardMaterialLexer{}
	l.scanner.Init(strings.NewReader(code))
	l.scanner.Mode = scanner.ScanIdents | scanner.ScanInts | scanner.ScanFloats |
		scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	l.scanner.Error = func(s *scanner.Scanner, message string) {
		if l.err == nil {
			l.err = fmt.Errorf("Forward+ material token at %s: %s", s.Position, message)
		}
	}
	l.next()
	for _, wanted := range []string{"shader_type", "spatial", ";"} {
		if l.text() != wanted || l.err != nil {
			return zero, l.failure("expected a generated spatial shader")
		}
		l.next()
	}
	var out forwardMaterialBudget
	seen := map[string]bool{}
	depth := 0
	previous := ""
	for l.token != scanner.EOF {
		if l.err != nil {
			return zero, l.err
		}
		if l.token != scanner.Ident || l.text() != "uniform" {
			switch l.token {
			case '{':
				depth++
			case '}':
				depth--
				if depth < 0 {
					return zero, l.failure("unbalanced shader scope")
				}
			}
			previous = l.text()
			l.next()
			continue
		}
		global := previous == "global"
		if depth != 0 || previous == "instance" {
			return zero, l.failure("only top-level material uniforms are qualified")
		}
		l.next()
		kind := l.text()
		var lane uint64
		switch kind {
		case "sampler2D", "samplerCube":
		case "bool", "bvec2", "bvec3", "bvec4", "int", "ivec2", "ivec3", "ivec4",
			"uint", "uvec2", "uvec3", "uvec4", "float", "vec2", "vec3", "vec4":
			lane = 16
		case "mat2":
			lane = 32
		case "mat3":
			lane = 48
		case "mat4":
			lane = 64
		default:
			return zero, l.failure("unqualified uniform type " + kind)
		}
		l.next()
		name := l.text()
		if l.token != scanner.Ident || seen[name] {
			return zero, l.failure("missing or duplicate uniform name " + name)
		}
		seen[name] = true
		l.next()

		if global && (name != "x5_unit_clock" || kind != "vec4" || l.token != ';') {
			return zero, l.failure("unqualified global uniform")
		}
		count := uint64(1)
		if l.token == '[' {
			if kind == "samplerCube" {
				return zero, l.failure("cubemap arrays have no qualified material binding")
			}
			l.next()
			n, err := strconv.ParseUint(l.text(), 10, 32)
			if l.token != scanner.Int || err != nil || n == 0 {
				return zero, l.failure("uniform array extent must be a positive decimal uint32 literal")
			}
			count = n
			l.next()
			if l.token != ']' {
				return zero, l.failure("unresolved or multidimensional uniform array")
			}
			l.next()
		}
		if err := l.declarationTail(); err != nil {
			return zero, err
		}

		if lane == 0 {
			out.sampledImages += count
		} else {
			out.uniformBytes += count * lane
		}
		if out.sampledImages > uint64(^uint32(0)) || out.uniformBytes > uint64(^uint32(0)) {
			return zero, l.failure("material declarations exceed the qualified uint32 resource ABI")
		}
		previous = ";"
	}
	if l.err != nil {
		return zero, l.err
	}
	if depth != 0 {
		return zero, l.failure("unbalanced shader scope")
	}
	return out, nil
}

func forwardMaterialHint(name string) bool {
	switch name {
	case "source_color", "hint_range", "hint_enum", "hint_normal", "hint_anisotropy",
		"hint_default_white", "hint_default_black", "hint_default_transparent",
		"hint_roughness_r", "hint_roughness_g", "hint_roughness_b", "hint_roughness_a",
		"hint_roughness_gray", "hint_roughness_normal",
		"hint_screen_texture", "hint_depth_texture", "hint_normal_roughness_texture",
		"filter_nearest", "filter_linear", "filter_nearest_mipmap", "filter_linear_mipmap",
		"filter_nearest_mipmap_anisotropic", "filter_linear_mipmap_anisotropic",
		"repeat_enable", "repeat_disable":
		return true
	}
	return false
}

const forwardMaterialAdapterUniformBytes uint64 = 16

func forwardAdapterBudget(code string) uint64 {
	n := forwardMaterialAdapterUniformBytes
	if strings.Contains(code, "_mipmap") || strings.Contains(code, "x5_footprint(") {
		n += 16
		if strings.Contains(code, "x5_ui_preview") {
			n += 32
		}
		if strings.Contains(code, "x5_color_") {
			n += 16
		}
	}
	return n
}

type currentSymbolPartialMipProfile struct {
	raster string
	levels [3]int
}

func admitForwardSpatialMaterial(code string, observe func() (presentation.SourceVulkanLimits, error)) error {
	return admitForwardSpatialMaterialProfile(code, nil, observe)
}

func admitForwardSpatialMaterialProfile(code string, partial *currentSymbolPartialMipProfile, observe func() (presentation.SourceVulkanLimits, error)) error {
	return (*forwardLayoutCache)(nil).admit(code, partial, observe)
}

type forwardLayoutCache struct {
	current, previous map[string]forwardMaterialBudget
}

func (c *forwardLayoutCache) advance() {
	c.current, c.previous = c.previous, c.current
	clear(c.current)
}

func (c *forwardLayoutCache) admit(code string, partial *currentSymbolPartialMipProfile, observe func() (presentation.SourceVulkanLimits, error)) error {
	var budget forwardMaterialBudget
	var found bool
	reuse := c != nil && partial == nil
	if reuse {
		budget, found = c.current[code]
		if !found {
			budget, found = c.previous[code]
		}
	}
	if !found {
		var err error
		budget, err = spatialForwardMaterialBudget(code)
		if err != nil {
			return &nap.UnsupportedCurrent{Operation: err.Error()}
		}
		if partial != nil {
			expected, err := currentSymbolMipCode(partial.raster, partial.levels)
			if err != nil {
				return err
			}
			if partial.levels == ([3]int{}) || expected != code {
				return &nap.UnsupportedCurrent{Operation: "Forward+ partial-mip material differs from its exact retained Symbol profile"}
			}
		} else if err := admitForwardSpatialMipPrograms(code); err != nil {
			return &nap.UnsupportedCurrent{Operation: err.Error()}
		}
		budget.uniformBytes += forwardAdapterBudget(code)
	}
	if reuse {
		if c.current == nil {
			c.current = make(map[string]forwardMaterialBudget)
		}
		c.current[code] = budget
	}
	limits, err := observe()
	if err != nil {
		return err
	}
	if err := limits.ValidateMaterial(budget.sampledImages, budget.uniformBytes); err != nil {
		return &nap.UnsupportedCurrent{Operation: err.Error()}
	}
	return nil
}
