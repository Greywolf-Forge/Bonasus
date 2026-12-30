package theme

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"bonasusx5/internal/assets"
)

type Style struct {
	Name, Layer, File string
	registry          *Registry
	Line              int
}

func (s Style) SameRegistry(other Style) bool { return s.registry == other.registry }

type controlProperty struct {
	key   property
	value value
}

type Registry struct {
	control   *controlProperty
	styles    map[string]*Style
	aliases   map[string]string
	scopes    map[string]*definition
	namespace string
}

type resourceOwner interface {
	OpenThemeResource(namespace, relative string) (io.ReadCloser, assets.Source, error)
}

func Load(owner resourceOwner, entry string) (*Registry, error) {
	name := strings.ReplaceAll(entry, "\\", "/")
	if !fs.ValidPath(name) || !strings.EqualFold(path.Ext(name), ".thm") {
		return nil, fmt.Errorf("invalid theme entry %q", entry)
	}
	parts := strings.Split(name, "/")
	n := 0
	switch {
	case len(parts) >= 2 && strings.EqualFold(parts[0], "Resource"):
		n = 1
	case len(parts) >= 4 && strings.EqualFold(parts[0], "Mods") && strings.EqualFold(parts[2], "Resource"):
		n = 3
	default:

		bound, ok := owner.(interface{ IsAssetTheme(string) bool })
		if !ok || !bound.IsAssetTheme(name) {
			return nil, fmt.Errorf("unknown theme namespace in %q", entry)
		}
		n = len(parts) - 1
	}
	r := &Registry{styles: make(map[string]*Style), aliases: make(map[string]string), scopes: map[string]*definition{"": newDefinition("")}, namespace: strings.Join(parts[:n], "/")}
	p := parser{r: r, owner: owner, namespace: strings.Join(parts[:n], "/"), stack: make(map[string]bool)}
	if e := p.file(strings.Join(parts[n:], "/"), "", ""); e != nil {
		return nil, e
	}
	return r, nil
}

func (r *Registry) Lookup(request string) (*Style, error) {
	style, e := r.exact(request)
	if style == nil && e == nil {
		style, e = r.exact("SF_CtrlTheme_Civ4_Control_" + request)
	}
	if style == nil {
		return nil, e
	}
	copy := *style
	return &copy, nil
}
func (r *Registry) exact(name string) (*Style, error) {
	if s := r.styles[name]; s != nil {
		return s, nil
	}
	if _, registered := r.aliases[name]; !registered {
		return nil, nil
	}
	seen := make(map[string]bool)
	for {
		if s := r.styles[name]; s != nil {
			return s, nil
		}
		next, found := r.aliases[name]
		if !found || next == "" {
			return nil, fmt.Errorf("theme property %q does not refer to a style", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("cyclic theme alias %q", name)
		}
		seen[name] = true
		name = next
	}
}

type parser struct {
	fonts     map[fontKey]value
	r         *Registry
	owner     resourceOwner
	namespace string
	stack     map[string]bool
}

func (p *parser) file(name, space, scope string) error {
	if !fs.ValidPath(name) || strings.ContainsAny(name, ":\\") {
		return fmt.Errorf("invalid theme include %q", name)
	}
	reader, src, e := p.owner.OpenThemeResource(p.namespace, name)
	if e != nil {
		return e
	}
	data, e := io.ReadAll(reader)
	if e = errors.Join(e, reader.Close()); e != nil {
		return e
	}
	key := src.Layer + "/" + src.Path
	if p.stack[key] {
		return fmt.Errorf("cyclic theme include %s", key)
	}
	p.stack[key] = true
	defer delete(p.stack, key)
	l := lexer{text: strings.TrimPrefix(string(data), "\ufeff"), line: 1}
	if e = l.advance(); e == nil {
		e = p.block(&l, src, name, space, scope, false)
	}
	if e != nil {
		return fmt.Errorf("%s:%d: %w", key, l.line, e)
	}
	return nil
}

func qualify(name, space string) string {
	if strings.HasPrefix(name, ".") {
		name = space + name
	}
	return strings.ReplaceAll(name, ".", "_")
}

func (p *parser) block(l *lexer, src assets.Source, file, space, scope string, nested bool) error {
	for l.t.kind != end {
		if l.t.text == "}" {
			if !nested {
				return errors.New("unexpected closing brace")
			}
			return l.advance()
		}
		if l.t.text == ";" {
			if e := l.advance(); e != nil {
				return e
			}
			continue
		}
		line := l.t.line
		first, e := l.word()
		if e != nil {
			return e
		}
		switch first {
		case "include", "resource_path":
			if l.t.kind != quoted {
				return fmt.Errorf("%s needs a resource path", first)
			}
			arg := strings.ReplaceAll(l.t.text, "\\", "/")
			if e = l.advance(); e != nil {
				return e
			}
			if e = l.take(";"); e != nil {
				return e
			}
			if first == "resource_path" {
				if arg == "../Resource" {
					arg = "Resource"
				}
				if !strings.EqualFold(arg, p.namespace) {
					return fmt.Errorf("resource_path %q differs from %q", arg, p.namespace)
				}
				continue
			}
			prefix := p.namespace + "/"
			if len(arg) > len(prefix) && strings.EqualFold(arg[:len(prefix)], prefix) {
				arg = arg[len(prefix):]
			} else {
				if !fs.ValidPath(arg) {
					return fmt.Errorf("invalid relative theme include %q", arg)
				}
				arg = path.Join(path.Dir(file), arg)
			}
			if e = p.file(arg, space, scope); e != nil {
				return e
			}
		case "with", "style":
			raw, e := l.word()
			if e != nil {
				return e
			}
			name := qualify(raw, space)
			if e = l.take("{"); e != nil {
				return e
			}
			namespace, owner := space, scope
			if first == "with" {
				namespace = name
			} else {
				if e = p.define(name, src, line); e != nil {
					return e
				}
				owner = name
			}
			if e = p.block(l, src, file, namespace, owner, true); e != nil {
				return e
			}
		case "map":
			property, e := l.word()
			if e != nil {
				return e
			}
			if scope == "" {
				return errors.New("map outside a style")
			}
			if e = l.take("="); e != nil {
				return e
			}
			target, e := l.word()
			if e != nil {
				return e
			}
			if e = l.take(";"); e != nil {
				return e
			}
			p.r.scopes[scope].maps[qualify(property, space)] = qualify(target, space)
		case "skin":
			name, e := l.word()
			if e != nil {
				return e
			}
			if e = l.take("{"); e != nil {
				return e
			}
			value, e := readSkin(l, space)
			if e != nil {
				return e
			}
			p.set("", qualify(name, space), value)
		default:
			if l.t.text == "{" && scope == "" {
				name := qualify(first, space)
				if e = p.define(name, src, line); e != nil {
					return e
				}
				if e = l.advance(); e != nil {
					return e
				}
				if e = p.block(l, src, file, space, name, true); e != nil {
					return e
				}
				continue
			}
			isTyped := constructor(first)
			name := first
			if isTyped {
				name, e = l.word()
				if e != nil {
					return e
				}
			}
			name = qualify(name, space)
			if l.t.text == "{" {
				if isTyped {
					return fmt.Errorf("typed declaration %q cannot contain a block", name)
				}
				if e = l.advance(); e != nil {
					return e
				}
				if l.t.text == "layer" || l.t.text == "}" {
					body, e := readSkin(l, space)
					if e != nil {
						return e
					}
					p.set(scope, name, body)
				} else {
					id := scope + "[" + name + "]"
					if e = p.define(id, src, line); e != nil {
						return e
					}
					p.r.scopes[id].parent = scope
					p.set(scope, name, value{kind: styleRef, name: id})
					if e = p.block(l, src, file, space, id, true); e != nil {
						return e
					}
				}
				continue
			}
			if e = l.take("="); e != nil {
				return e
			}
			v, e := expression(l, space)
			if e != nil {
				return e
			}
			owner := scope
			if isTyped {
				owner = ""
			}
			p.set(owner, name, v)
			if l.t.text == ":" {
				if e = l.advance(); e != nil {
					return e
				}
				if _, e = l.word(); e != nil {
					return e
				}
			}
			if l.t.text == ";" {
				if e = l.advance(); e != nil {
					return e
				}
			}
			if l.t.text == ":" {
				if e = l.advance(); e != nil {
					return e
				}
				if _, e = l.word(); e != nil {
					return e
				}
				if e = l.take(";"); e != nil {
					return e
				}
			}

		}
	}
	if nested {
		return errors.New("unterminated theme block")
	}
	return nil
}
func (p *parser) define(name string, src assets.Source, line int) error {
	if p.r.styles[name] != nil {
		return fmt.Errorf("duplicate style %q", name)
	}
	p.r.styles[name] = &Style{Name: name, Layer: src.Layer, File: src.Path, Line: line, registry: p.r}
	p.r.scopes[name] = newDefinition("")
	return nil
}

type tokenKind uint8

const (
	end tokenKind = iota
	word
	quoted
	symbol
)

type token struct {
	kind tokenKind
	text string
	line int
}
type lexer struct {
	text      string
	pos, line int
	t         token
}

func (l *lexer) advance() error {
	for l.pos < len(l.text) {
		c := l.text[l.pos]
		if c <= ' ' {
			l.pos++
			if c == '\n' {
				l.line++
			}
			continue
		}
		if strings.HasPrefix(l.text[l.pos:], "//") {
			n := strings.IndexByte(l.text[l.pos:], '\n')
			if n < 0 {
				l.pos = len(l.text)
			} else {
				l.pos += n
			}
			continue
		}
		if strings.HasPrefix(l.text[l.pos:], "/*") {
			n := strings.Index(l.text[l.pos+2:], "*/")
			if n < 0 {
				return errors.New("unterminated comment")
			}
			end := l.pos + n + 4
			l.line += strings.Count(l.text[l.pos:end], "\n")
			l.pos = end
			continue
		}
		start := l.pos
		l.pos++
		if c == '"' {
			start = l.pos
			var value strings.Builder
			for l.pos < len(l.text) {
				b := l.text[l.pos]
				l.pos++
				if b == '\n' || b == '\r' || b == 0 {
					return errors.New("invalid character in theme string")
				}
				if b == '\\' && l.pos < len(l.text) && (l.text[l.pos] == '"' || l.text[l.pos] == '\\') {
					value.WriteString(l.text[start : l.pos-1])
					value.WriteByte(l.text[l.pos])
					l.pos++
					start = l.pos
					continue
				}
				if b == '"' {
					value.WriteString(l.text[start : l.pos-1])
					l.t = token{quoted, value.String(), l.line}
					return nil
				}
			}
			return errors.New("unterminated string")
		}
		if strings.ContainsRune("{}()[]=;:,", rune(c)) {
			l.t = token{symbol, l.text[start:l.pos], l.line}
			return nil
		}
		for l.pos < len(l.text) && l.text[l.pos] > ' ' && !strings.ContainsRune("{}()[]=;:,/\"", rune(l.text[l.pos])) {
			l.pos++
		}
		l.t = token{word, l.text[start:l.pos], l.line}
		return nil
	}
	l.t = token{kind: end, line: l.line}
	return nil
}
func (l *lexer) word() (string, error) {
	v := l.t
	if v.kind != word {
		return "", fmt.Errorf("expected an identifier, got %q", v.text)
	}
	return v.text, l.advance()
}
func (l *lexer) take(s string) error {
	if l.t.text != s {
		return fmt.Errorf("expected %q, got %q", s, l.t.text)
	}
	return l.advance()
}
