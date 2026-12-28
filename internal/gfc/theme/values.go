package theme

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type kind uint8

const (
	symbolValue kind = iota + 1
	literal
	numberValue
	call
	selection
	styleRef
	skin
	layer
)

type value struct {
	kind   kind
	name   string
	args   []value
	fields map[string]value
}
type definition struct {
	parent string
	props  map[string]value
	maps   map[string]string
}

func newDefinition(parent string) *definition {
	return &definition{parent: parent, props: make(map[string]value), maps: make(map[string]string)}
}
func constructor(s string) bool {
	switch s {
	case "GColor", "GColorCombine", "GFlags", "GBitmap", "GFont", "GRectMargin", "GRangeMargin", "GSize", "GPoint", "GPropertyId", "GInputBinding":
		return true
	}
	return false
}
func (p *parser) set(scope, key string, v value) {
	if v.kind == call && v.name == "GBitmap" && len(v.args) == 0 {
		return
	}
	if v.kind == call && v.name == "GFont" {
		v = p.registerFont(key, v)
	}
	p.r.scopes[scope].props[key] = v
	if scope == "" {
		target := ""
		if v.kind == symbolValue || v.kind == styleRef {
			target = v.name
		}
		p.r.aliases[key] = target
	}
}
func expression(l *lexer, space string) (value, error) {
	t := l.t
	if t.kind != word && t.kind != quoted {
		return value{}, fmt.Errorf("expected a value, got %q", t.text)
	}
	if e := l.advance(); e != nil {
		return value{}, e
	}
	if t.kind == quoted {
		return value{kind: literal, name: t.text}, nil
	}
	if _, e := strconv.ParseFloat(t.text, 64); e == nil {
		return value{kind: numberValue, name: t.text}, nil
	}
	if l.t.text == "(" {
		if !constructor(t.text) {
			return value{}, fmt.Errorf("unknown theme constructor %s", t.text)
		}
		if e := l.advance(); e != nil {
			return value{}, e
		}
		v := value{kind: call, name: t.text}
		if l.t.text != ")" {
			for {
				arg, e := expression(l, space)
				if e != nil {
					return value{}, e
				}
				v.args = append(v.args, arg)
				if l.t.text != "," {
					break
				}
				if e = l.advance(); e != nil {
					return value{}, e
				}
			}
		}
		return v, l.take(")")
	}
	v := value{kind: symbolValue, name: qualify(t.text, space)}
	if l.t.text == "[" {
		if e := l.advance(); e != nil {
			return value{}, e
		}
		prop, e := l.word()
		if e != nil {
			return value{}, e
		}
		v.kind = selection
		v.args = []value{{kind: symbolValue, name: qualify(prop, space)}}
		return v, l.take("]")
	}
	return v, nil
}
func readSkin(l *lexer, space string) (value, error) {
	v := value{kind: skin}
	for l.t.text != "}" {
		if e := l.take("layer"); e != nil {
			return value{}, e
		}
		if e := l.take("{"); e != nil {
			return value{}, e
		}
		part := value{kind: layer, fields: make(map[string]value)}
		for l.t.text != "}" {
			key, e := l.word()
			if e != nil {
				return value{}, e
			}
			if strings.HasPrefix(key, ".") {
				return value{}, errors.New("relative skin layer field")
			}
			if e = l.take("="); e != nil {
				return value{}, e
			}
			raw, e := expression(l, space)
			if e != nil {
				return value{}, e
			}
			part.fields[key] = raw
			if l.t.text == ";" {
				if e = l.advance(); e != nil {
					return value{}, e
				}
			}
		}
		if e := l.advance(); e != nil {
			return value{}, e
		}
		v.args = append(v.args, part)
	}
	return v, l.take("}")
}

type property struct{ style, name string }

func (r *Registry) find(owner, key string) (value, bool, error) {
	v, _, ok, err := r.lookup(owner, key, nil)
	return v, ok, err
}

func (r *Registry) lookup(owner, key string, void map[property]bool) (value, string, bool, error) {
	if r.control != nil && r.control.key == (property{owner, key}) {
		return r.control.value, owner, true, nil
	}
	seen := make(map[string]bool)
	for owner != "" {
		if seen[owner] {
			return value{}, "", false, fmt.Errorf("cyclic theme namespace map %s[%s]", owner, key)
		}
		seen[owner] = true
		d := r.scopes[owner]
		if d == nil {

			style, err := r.exact(owner)
			if err != nil {
				return value{}, "", false, err
			}
			if style == nil {
				return value{}, "", false, fmt.Errorf("undeclared theme style %s", owner)
			}
			owner = style.Name
			continue
		}
		if v, found := d.props[key]; found && !void[property{owner, key}] {
			return v, owner, true, nil
		}
		prefix, target := "", ""
		for ns, dest := range d.maps {
			if len(ns) > len(prefix) && (key == ns || strings.HasPrefix(key, ns+"_")) {
				prefix, target = ns, dest
			}
		}
		if target == "" {
			break
		}
		for scope := d.parent; scope != ""; scope = r.scopes[scope].parent {
			v, ok := r.scopes[scope].props[target]
			if !ok {
				continue
			}
			if v.kind != symbolValue && v.kind != styleRef {
				return value{}, "", false, fmt.Errorf("theme map %s is not a style", target)
			}
			target = v.name
			break
		}
		if r.scopes[target] == nil {
			style, e := r.exact(target)
			if e != nil {
				return value{}, "", false, e
			}
			if style == nil {
				return value{}, "", false, fmt.Errorf("unregistered theme map %s", target)
			}
			target = style.Name
		}
		owner = target
	}
	v, ok := r.scopes[""].props[key]
	return v, "", ok && !void[property{"", key}], nil
}

func (r *Registry) declared(key string) bool {
	if _, alias := r.aliases[key]; alias || r.styles[key] != nil || r.scopes[key] != nil {
		return true
	}
	for _, d := range r.scopes {
		if _, ok := d.props[key]; ok {
			return true
		}
	}
	return false
}

func (r *Registry) resolve(owner, key string) (value, error) {
	seen := make(map[property]bool)
	var void map[property]bool
	var asked, stored property
	for {
		pos := property{owner, key}
		if seen[pos] {
			return value{}, fmt.Errorf("cyclic theme property %s[%s]", owner, key)
		}
		seen[pos] = true
		v, at, ok, e := r.lookup(owner, key, void)
		if e != nil {
			return value{}, e
		}
		if !ok {
			if asked.name == "" || r.declared(key) {
				return value{}, fmt.Errorf("unresolved theme property %s[%s]", owner, key)
			}
			if void == nil {
				void = make(map[property]bool)
			}
			void[stored] = true
			owner, key, asked = asked.style, asked.name, property{}
			delete(seen, property{owner, key})
			continue
		}
		asked, stored = pos, property{at, key}
		switch v.kind {
		case symbolValue:
			key = v.name
		case selection:
			owner = v.name
			key = v.args[0].name
		default:
			return v, nil
		}
	}
}
func (r *Registry) evaluate(owner string, v value) (value, error) {
	switch v.kind {
	case symbolValue:
		return r.resolve(owner, v.name)
	case selection:
		return r.resolve(v.name, v.args[0].name)
	}
	return v, nil
}
