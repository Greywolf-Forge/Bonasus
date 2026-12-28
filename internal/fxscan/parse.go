// SPDX-License-Identifier: MIT

package fxscan

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Assignment struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Line  int    `json:"line"`
}
type Parameter struct {
	Name        string       `json:"name"`
	Type        string       `json:"type"`
	Semantic    string       `json:"semantic,omitempty"`
	Register    string       `json:"register,omitempty"`
	Array       string       `json:"array,omitempty"`
	Default     string       `json:"default,omitempty"`
	Annotations []Assignment `json:"annotations,omitempty"`
	Line        int          `json:"line"`
}
type Sampler struct {
	Parameter
	States []Assignment `json:"states"`
}
type Program struct {
	Stage      string `json:"stage"`
	Profile    string `json:"profile"`
	Entry      string `json:"entry"`
	Expression string `json:"expression"`
}
type Pass struct {
	Name        string       `json:"name"`
	Ordinal     int          `json:"ordinal"`
	Line        int          `json:"line"`
	Annotations []Assignment `json:"annotations,omitempty"`
	States      []Assignment `json:"states"`
	Programs    []Program    `json:"programs,omitempty"`
}
type Technique struct {
	Name        string       `json:"name"`
	Ordinal     int          `json:"ordinal"`
	Line        int          `json:"line"`
	Annotations []Assignment `json:"annotations,omitempty"`
	Passes      []Pass       `json:"passes"`
}
type Include struct {
	Name      string `json:"name"`
	Line      int    `json:"line"`
	Delimiter string `json:"delimiter"`
}
type Directive struct {
	Text string `json:"text"`
	Line int    `json:"line"`
}
type Result struct {
	Format         string          `json:"format"`
	SHA256         string          `json:"sha256"`
	Bytes          int             `json:"bytes"`
	ParseStatus    string          `json:"parse_status"`
	Includes       []Include       `json:"includes,omitempty"`
	Directives     []Directive     `json:"directives,omitempty"`
	Parameters     []Parameter     `json:"parameters,omitempty"`
	Samplers       []Sampler       `json:"samplers,omitempty"`
	Techniques     []Technique     `json:"techniques,omitempty"`
	BinaryMetadata *BinaryMetadata `json:"binary_metadata,omitempty"`
	Diagnostics    []string        `json:"diagnostics,omitempty"`
}
type BinaryMetadata struct {
	Shader           *D3D9Program    `json:"shader,omitempty"`
	Compiled         *CompiledEffect `json:"compiled,omitempty"`
	Magic            string          `json:"magic"`
	StringCandidates []string        `json:"string_candidates,omitempty"`
	Meaning          string          `json:"meaning"`
}
type token struct {
	s    string
	line int
}

func SHA(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func Parse(b []byte) (Result, error) {
	r := Result{Bytes: len(b), SHA256: SHA(b), Format: "unknown", ParseStatus: "rejected"}
	if len(b) == 0 {
		return r, fmt.Errorf("empty effect")
	}
	if len(b) >= 4 && binary.LittleEndian.Uint32(b) == 0xfeff0901 {
		r.Format = "d3dx9-effect"
		c, err := parseFXO(b)
		if err != nil {
			return r, err
		}
		r.ParseStatus = "decoded-structure-program-semantics-opaque"
		r.BinaryMetadata = &BinaryMetadata{Magic: "0xfeff0901", Compiled: c, Meaning: "typed FXO tables, instruction tokens, CTAB and bounded payload references; no device validation, expression evaluation, runtime selection or execution qualification"}
		return r, nil
	}
	if len(b) >= 4 {
		v := binary.LittleEndian.Uint32(b)
		if v>>16 == 0xffff || v>>16 == 0xfffe {
			r.Format = "d3d9-shader-token-stream"
			program, err := decodeD3D9Shader(b)
			if err != nil {
				return r, err
			}
			r.ParseStatus = program.Status
			r.BinaryMetadata = &BinaryMetadata{Magic: fmt.Sprintf("0x%08x", v), Shader: program, Meaning: "instruction tokens and CTAB declarations; no device validation or execution qualification"}
			return r, nil
		}
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return r, fmt.Errorf("unknown binary effect format")
	}
	for _, v := range b {
		if v < 32 && v != '\t' && v != '\n' && v != '\r' {
			return r, fmt.Errorf("non-text effect bytes")
		}
	}
	ts, dirs, err := lex(string(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
	if err != nil {
		return r, err
	}
	r.Format = "hlsl-effect-source"
	r.Directives = dirs
	for _, d := range dirs {
		directive := strings.TrimSpace(strings.TrimPrefix(d.Text, "#"))
		directive = strings.ReplaceAll(strings.ReplaceAll(directive, "\\\r\n", ""), "\\\n", "")
		parts, _, e := lex(directive)
		if e != nil {
			return r, fmt.Errorf("line %d: directive: %w", d.Line, e)
		}
		if len(parts) == 0 || parts[0].s != "include" {
			continue
		}
		if len(parts) == 2 && strings.HasPrefix(parts[1].s, "\"") && strings.HasSuffix(parts[1].s, "\"") {
			r.Includes = append(r.Includes, Include{parts[1].s[1 : len(parts[1].s)-1], d.Line, "quoted"})
			continue
		}
		if len(parts) >= 3 && parts[1].s == "<" && parts[len(parts)-1].s == ">" {
			name := ""
			for _, t := range parts[2 : len(parts)-1] {
				name += t.s
			}
			r.Includes = append(r.Includes, Include{name, d.Line, "angle"})
			continue
		}
		r.Includes = append(r.Includes, Include{joined(parts[1:]), d.Line, "expression"})
		r.Diagnostics = append(r.Diagnostics, fmt.Sprintf("line %d: nonliteral include is unresolved", d.Line))
	}
	if err = balanced(ts); err != nil {
		return r, err
	}
	sourceBody := false
	for i := 0; i < len(ts); {
		if ts[i].s == ";" {
			i++
			continue
		}
		if ts[i].s == "technique" || ts[i].s == "technique10" || ts[i].s == "technique11" {
			t, end, e := parseTechnique(ts, i)
			if e != nil {
				return r, e
			}
			t.Ordinal = len(r.Techniques)
			r.Techniques = append(r.Techniques, t)
			i = end
			continue
		}
		start := i
		par, br := 0, 0
		eq := false
		found := false
		for i < len(ts) {
			switch ts[i].s {
			case "<":
				if par == 0 && br == 0 && !eq {
					end := matching(ts, i, "<", ">")
					if end == len(ts)-1 && ts[end].s != ">" {
						return r, fmt.Errorf("line %d: unclosed annotation", ts[i].line)
					}
					i = end
				}
			case "(":
				par++
			case ")":
				par--
			case "[":
				br++
			case "]":
				br--
			case "=":
				if par == 0 && br == 0 {
					eq = true
				}
			case "{":
				if par == 0 && br == 0 {
					end := matching(ts, i, "{", "}")
					if !eq {
						for _, headerToken := range ts[start:i] {
							if headerToken.s == "(" || headerToken.s == "struct" || headerToken.s == "cbuffer" {
								sourceBody = true
							}
						}
						i = end + 1
						found = true
					} else {
						i = end
					}
				}
			case ";":
				if par == 0 && br == 0 {
					stmt := ts[start:i]
					p, ok, e := parameter(stmt)
					if e != nil {
						return r, e
					}
					if ok {
						if strings.HasPrefix(p.Type, "sampler") {
							var states []Assignment
							for k, v := range stmt {
								if v.s == "{" {
									states, e = assignments(stmt[k+1 : matching(stmt, k, "{", "}")])
									if e != nil {
										return r, e
									}
									break
								}
							}
							r.Samplers = append(r.Samplers, Sampler{p, states})
						} else {
							r.Parameters = append(r.Parameters, p)
						}
					}
					i++
					found = true
				}
			}
			if found {
				break
			}
			i++
		}
		if !found && start < len(ts) {
			r.Diagnostics = append(r.Diagnostics, fmt.Sprintf("line %d: trailing tokens not classified", ts[start].line))
		}
	}
	if len(r.Techniques) == 0 && len(r.Parameters) == 0 && len(r.Samplers) == 0 && len(r.Directives) == 0 && !sourceBody {
		return r, fmt.Errorf("no source tokens")
	}
	r.ParseStatus = "lexical-structure-only"
	if len(dirs) > 0 {
		r.Diagnostics = append(r.Diagnostics, "preprocessor directives retained, not evaluated; conditional branches may both be inventoried")
	}
	return r, nil
}

func binaryStrings(b []byte) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(b); {
		if b[i] < 32 || b[i] > 126 {
			i++
			continue
		}
		j := i
		for j < len(b) && b[j] >= 32 && b[j] <= 126 {
			j++
		}
		s := string(b[i:j])
		if len(s) >= 4 && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
		i = j
	}
	return out
}
func lex(s string) ([]token, []Directive, error) {
	var out []token
	var dirs []Directive
	line := 1
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\n' {
			line++
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			at := line
			i += 2
			closed := false
			for i < len(s) {
				if s[i] == '\n' {
					line++
				}
				if s[i] == '*' && i+1 < len(s) && s[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, nil, fmt.Errorf("line %d: unterminated comment", at)
			}
			continue
		}
		if c == '#' {
			at := line
			start := i
			for i < len(s) {
				if s[i] == '\n' {
					if i > start && (s[i-1] == '\\' || (s[i-1] == '\r' && i > start+1 && s[i-2] == '\\')) {
						line++
						i++
						continue
					}
					break
				}
				i++
			}
			dirs = append(dirs, Directive{s[start:i], at})
			continue
		}
		start, at := i, line
		if c == '"' || c == '\'' {
			quote := c
			i++
			closed := false
			for i < len(s) {
				if s[i] == '\\' && i+1 < len(s) {
					i += 2
					continue
				}
				if s[i] == quote {
					i++
					closed = true
					break
				}
				if s[i] == '\n' {
					line++
				}
				i++
			}
			if !closed {
				return nil, nil, fmt.Errorf("line %d: unterminated string", at)
			}
		} else if ident(c) || c >= '0' && c <= '9' {
			for i < len(s) && (ident(s[i]) || s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
				i++
			}
		} else {
			i++
			if i < len(s) && ((c == '=' && s[i] == '=') || (c == '!' && s[i] == '=') || (c == '<' && s[i] == '=') || (c == '>' && s[i] == '=')) {
				i++
			}
		}
		out = append(out, token{s[start:i], at})
	}
	return out, dirs, nil
}
func ident(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func balanced(ts []token) error {
	var stack []token
	for _, t := range ts {
		switch t.s {
		case "{", "(", "[":
			stack = append(stack, t)
		case "}", ")", "]":
			if len(stack) == 0 {
				return fmt.Errorf("line %d: unexpected %s", t.line, t.s)
			}
			p := stack[len(stack)-1]
			if (p.s == "{" && t.s != "}") || (p.s == "(" && t.s != ")") || (p.s == "[" && t.s != "]") {
				return fmt.Errorf("line %d: mismatched delimiter", t.line)
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		return fmt.Errorf("line %d: unclosed %s", stack[0].line, stack[0].s)
	}
	return nil
}
func matching(ts []token, i int, open, close string) int {
	depth := 0
	for j := i; j < len(ts); j++ {
		if ts[j].s == open {
			depth++
		}
		if ts[j].s == close {
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return len(ts) - 1
}
func joined(ts []token) string {
	a := make([]string, len(ts))
	for i, t := range ts {
		a[i] = t.s
	}
	return strings.Join(a, " ")
}
func assignments(ts []token) ([]Assignment, error) {
	var out []Assignment
	start, depth := 0, 0
	for i, t := range ts {
		switch t.s {
		case "{", "(", "[":
			depth++
		case "}", ")", "]":
			depth--
		case ";":
			if depth != 0 {
				continue
			}
			part := ts[start:i]
			start = i + 1
			if len(part) == 0 {
				continue
			}
			found := false
			for k, v := range part {
				if v.s != "=" {
					continue
				}
				if k == 0 || k+1 == len(part) {
					return nil, fmt.Errorf("line %d: incomplete state/annotation assignment", part[0].line)
				}
				name := joined(part[:k])
				if k >= 2 && (part[0].s == "string" || part[0].s == "bool" || part[0].s == "int" || part[0].s == "float" || part[0].s == "dword") {
					name = joined(part[1:k])
				}
				out = append(out, Assignment{name, joined(part[k+1:]), part[0].line})
				found = true
				break
			}
			if !found {
				return nil, fmt.Errorf("line %d: unclassified state/annotation statement", part[0].line)
			}
		}
	}
	if start < len(ts) {
		return nil, fmt.Errorf("line %d: unterminated state/annotation statement", ts[start].line)
	}
	return out, nil
}
func annotations(ts []token) ([]Assignment, error) {
	if len(ts) == 0 {
		return nil, nil
	}
	if ts[0].s != "<" {
		return nil, fmt.Errorf("line %d: unclassified technique/pass header", ts[0].line)
	}
	end := matching(ts, 0, "<", ">")
	if end < 1 || ts[end].s != ">" || end != len(ts)-1 {
		return nil, fmt.Errorf("line %d: malformed annotation", ts[0].line)
	}
	return assignments(ts[1:end])
}
func topLevelComma(ts []token) bool {
	depth := 0
	for _, t := range ts {
		switch t.s {
		case "(", "[", "{", "<":
			depth++
		case ")", "]", "}", ">":
			depth--
		case ",":
			if depth == 0 {
				return true
			}
		}
	}
	return false
}
func parameter(ts []token) (Parameter, bool, error) {
	if len(ts) < 2 {
		return Parameter{}, false, nil
	}
	i := 0
	for i < len(ts) && (ts[i].s == "static" || ts[i].s == "const" || ts[i].s == "uniform" || ts[i].s == "extern" || ts[i].s == "shared" || ts[i].s == "row_major" || ts[i].s == "column_major") {
		i++
	}
	if i+1 >= len(ts) {
		return Parameter{}, false, nil
	}
	typ := ts[i].s
	if !(strings.HasPrefix(typ, "float") || strings.HasPrefix(typ, "half") || strings.HasPrefix(typ, "int") || strings.HasPrefix(typ, "bool") || strings.HasPrefix(typ, "texture") || strings.HasPrefix(typ, "sampler") || typ == "dword" || typ == "matrix" || typ == "vector") {
		return Parameter{}, false, nil
	}
	p := Parameter{Name: ts[i+1].s, Type: typ, Line: ts[0].line}
	if topLevelComma(ts) {
		return p, false, fmt.Errorf("line %d: multiple global declarators require separate inventory entries; unsupported", p.Line)
	}
	if i+2 < len(ts) && ts[i+2].s == "(" {
		return Parameter{}, false, nil
	}
	depth := 0
	for j := i + 2; j < len(ts); j++ {
		switch ts[j].s {
		case "<":
			end := matching(ts, j, "<", ">")
			var e error
			p.Annotations, e = assignments(ts[j+1 : end])
			if e != nil {
				return p, false, e
			}
			j = end
		case "[":
			end := matching(ts, j, "[", "]")
			p.Array = joined(ts[j+1 : end])
			j = end
		case ":":
			if j+1 < len(ts) {
				if ts[j+1].s == "register" && j+2 < len(ts) && ts[j+2].s == "(" {
					end := matching(ts, j+2, "(", ")")
					p.Register = joined(ts[j+3 : end])
					j = end
				} else {
					p.Semantic = ts[j+1].s
					j++
				}
			}
		case "=":
			if depth == 0 {
				p.Default = joined(ts[j+1:])
				return p, true, nil
			}
		}
	}
	return p, true, nil
}
func parseTechnique(ts []token, start int) (Technique, int, error) {
	t := Technique{Line: ts[start].line}
	i := start + 1
	if i < len(ts) && ts[i].s != "{" && ts[i].s != "<" {
		t.Name = ts[i].s
		i++
	}
	hdr := i
	for i < len(ts) && ts[i].s != "{" {
		i++
	}
	if i == len(ts) {
		return t, i, fmt.Errorf("line %d: technique without body", t.Line)
	}
	var e error
	t.Annotations, e = annotations(ts[hdr:i])
	if e != nil {
		return t, i, e
	}
	end := matching(ts, i, "{", "}")
	for j := i + 1; j < end; {
		if ts[j].s == ";" {
			j++
			continue
		}
		if ts[j].s != "pass" {
			return t, end + 1, fmt.Errorf("line %d: unexpected technique member %s", ts[j].line, ts[j].s)
		}
		p := Pass{Ordinal: len(t.Passes), Line: ts[j].line}
		j++
		if j < end && ts[j].s != "{" && ts[j].s != "<" {
			p.Name = ts[j].s
			j++
		}
		ph := j
		for j < end && ts[j].s != "{" {
			j++
		}
		if j == end {
			return t, end + 1, fmt.Errorf("line %d: pass without body", p.Line)
		}
		p.Annotations, e = annotations(ts[ph:j])
		if e != nil {
			return t, j, e
		}
		pe := matching(ts, j, "{", "}")
		p.States, e = assignments(ts[j+1 : pe])
		if e != nil {
			return t, pe, e
		}
		for _, a := range p.States {
			if strings.EqualFold(a.Name, "VertexShader") || strings.EqualFold(a.Name, "PixelShader") {
				parts := strings.Fields(a.Value)
				if len(parts) >= 3 && parts[0] == "compile" {
					p.Programs = append(p.Programs, Program{a.Name, parts[1], parts[2], a.Value})
				}
			}
		}
		t.Passes = append(t.Passes, p)
		j = pe + 1
	}
	return t, end + 1, nil
}

func AnnotationString(a []Assignment, name string) string {
	for _, v := range a {
		if strings.EqualFold(v.Name, name) {
			s, e := strconv.Unquote(v.Value)
			if e == nil {
				return s
			}
			return ""
		}
	}
	return ""
}
