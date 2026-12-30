package xmlhost

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
)

type node struct {
	tag                           string
	preserveSpace, lexicalContent bool
	comment                       bool
	commentText                   string
	parent                        *node
	index                         int
	children                      []*node
	start, end                    int
}

type Cursor struct {
	Source        assets.Source
	catalog       *assets.Catalog
	codePage      CodePage
	root, current *node
	data          string
	schema        string
	types         map[string]string
	mapped        *node
	childNames    map[string]*node
	rowContainer  string
}

func (c *Cursor) Load(catalog *assets.Catalog, logical string) error {
	return c.LoadWithCodePage(catalog, logical, CommonACP)
}

func (c *Cursor) LoadWithCodePage(catalog *assets.Catalog, logical string, codePage CodePage) error {
	return c.LoadInfo(catalog, logical, codePage, nil)
}

func (c *Cursor) LoadInfo(catalog *assets.Catalog, logical string, codePage CodePage, extensions map[string][]string) error {
	d, err := readDocument(catalog, logical, codePage)
	if err != nil {
		return err
	}
	if names := extensions[d.root.tag]; len(names) != 0 {
		if err := d.appendExtensions(names); err != nil {
			return fmt.Errorf("%s: %w", logical, err)
		}
	}
	*c = Cursor{Source: d.source, codePage: codePage, catalog: catalog, root: d.root, current: d.root, data: d.data, schema: d.schema}
	return nil
}

func (c *Cursor) Reset() { *c = Cursor{} }
func (c *Cursor) Tag() string {
	if c.current == nil {
		return ""
	}
	return c.current.tag
}
func (c *Cursor) IsComment() bool { return c.current != nil && c.current.comment }
func (c *Cursor) RawText() string {
	if c.current == nil {
		return ""
	}
	if c.current.comment {
		return c.current.commentText
	}
	return c.data[c.current.start:c.current.end]
}
func (c *Cursor) Text() string { return strings.Trim(c.RawText(), " \t\r\n") }

func (c *Cursor) languageField(language *node) bool {
	if language == nil || language.comment || c.root == nil || c.root.tag != "Civ4GameText" {
		return false
	}
	record := language.parent
	if record == nil || record.tag != "TEXT" || record.parent != c.root {
		return false
	}
	for _, child := range record.children {
		if !child.comment {
			return child != language
		}
	}
	return false
}

func (c *Cursor) GameTextChild(tag string) bool {
	if c.ChildByTag(tag) {
		return true
	}
	if (tag != "Text" && tag != "Gender" && tag != "Plural") || !c.languageField(c.current) {
		return false
	}
	var match *node
	for _, child := range c.current.children {
		if !child.comment && strings.EqualFold(child.tag, tag) {
			if match != nil {
				return false
			}
			match = child
		}
	}
	return c.move(match)
}

func (c *Cursor) GameTextValue() string {
	n := c.current
	if n == nil || n.comment || n.preserveSpace || n.lexicalContent || len(n.children) > 0 {
		return c.RawText()
	}
	if c.languageField(n) || (strings.EqualFold(n.tag, "Text") && c.languageField(n.parent)) {
		return c.Text()
	}
	return c.RawText()
}

func (c *Cursor) NarrowText() (string, error) { return c.codePage.Encode(c.Text()) }

func (c *Cursor) SDKString() (string, error) {
	b, err := c.NarrowText()
	if err == nil || c.codePage != Windows1252 || !c.displayName() {
		return b, err
	}
	name, fitErr := c.codePage.encode(c.Text(), nameFits1252)
	if fitErr != nil || strings.HasPrefix(strings.ToUpper(name), "TXT_KEY_") {
		return "", err
	}
	return name, nil
}

func (c *Cursor) displayName() bool {
	match := func(path ...string) bool {
		p := c.current
		for i := len(path) - 1; i >= 0; i-- {
			if p == nil || p.tag != path[i] {
				return false
			}
			p = p.parent
		}
		return p == nil
	}
	return match("Civ4UnitInfos", "UnitInfos", "UnitInfo", "UniqueNames", "UniqueName") ||
		match("Civ4CivilizationInfos", "CivilizationInfos", "CivilizationInfo", "Cities", "City")
}

func (c *Cursor) Int() (int32, error) {
	kind, err := c.DataType()
	if err != nil {
		return 0, err
	}
	if kind == "boolean" {
		flag, err := c.Bool()
		if err != nil {
			return 0, err
		}
		const highWord = 1 << 16
		if flag {
			return highWord | 0xffff, nil
		}
		return highWord, nil
	}
	v, err := strconv.ParseInt(c.Text(), 10, 32)
	return int32(v), err
}

func (c *Cursor) Uint() (uint32, error) {
	v, e := strconv.ParseUint(c.Text(), 10, 32)
	return uint32(v), e
}
func (c *Cursor) Float() (float32, error) {

	v, err := strconv.ParseFloat(c.Text(), 64)
	if err != nil {
		return 0, err
	}
	f := float32(v)
	if math.IsInf(float64(f), 0) || math.IsNaN(float64(f)) {
		return 0, fmt.Errorf("non-finite XML float %q", c.Text())
	}
	return f, nil
}
func (c *Cursor) Bool() (bool, error) {
	switch c.Text() {
	case "1", "true", "TRUE":
		return true, nil
	case "0", "false", "FALSE":
		return false, nil
	default:
		return false, fmt.Errorf("invalid XML boolean %q", c.Text())
	}
}

func (c *Cursor) move(n *node) bool {
	if n == nil {
		return false
	}
	c.current = n
	return true
}

func childByTag(parent *node, tag string) *node {
	if parent != nil {
		for _, n := range parent.children {
			if !n.comment && n.tag == tag {
				return n
			}
		}
	}
	return nil
}

func (c *Cursor) Locate(path string) bool {
	parts := strings.Split(path, "/")
	if c.root == nil || parts[0] != c.root.tag {
		return false
	}
	n := c.root
	for _, tag := range parts[1:] {
		n = childByTag(n, tag)
		if n == nil {
			return false
		}
	}
	return c.move(n)
}

func (c *Cursor) UseElementRows(container string) {
	c.rowContainer = container
}

func (c *Cursor) step(parent *node, start, delta int) bool {
	for i := start; i >= 0 && i < len(parent.children); i += delta {
		n := parent.children[i]
		if !n.comment || parent.tag != c.rowContainer {
			return c.move(n)
		}
	}
	return false
}

func (c *Cursor) Child() bool {
	if c.current == nil {
		return false
	}
	return c.step(c.current, 0, 1)
}

func (c *Cursor) ChildByTag(tag string) bool {
	if c.current == nil {
		return false
	}
	if c.mapped == c.current {
		return c.move(c.childNames[tag])
	}
	return c.move(childByTag(c.current, tag))
}

func (c *Cursor) MapChildren() {
	c.mapped = c.current
	c.childNames = nil
	if c.current == nil {
		return
	}
	c.childNames = make(map[string]*node)
	for _, n := range c.current.children {
		if !n.comment && c.childNames[n.tag] == nil {
			c.childNames[n.tag] = n
		}
	}
}

func (c *Cursor) Parent() bool { return c.current != nil && c.move(c.current.parent) }
func (c *Cursor) Next() bool   { return c.sibling(1) }
func (c *Cursor) Prev() bool   { return c.sibling(-1) }
func (c *Cursor) sibling(delta int) bool {
	if c.current == nil || c.current.parent == nil {
		return false
	}
	return c.step(c.current.parent, c.current.index+delta, delta)
}
func (c *Cursor) FirstSiblingByTag(tag string) bool { return c.siblingByTag(tag, 0) }
func (c *Cursor) NextSiblingByTag(tag string) bool  { return c.siblingByTag(tag, 1) }
func (c *Cursor) siblingByTag(tag string, offset int) bool {
	if c.current == nil {
		return false
	}
	if c.current.parent == nil {
		return offset == 0 && c.current.tag == tag
	}
	for _, n := range c.current.parent.children[c.current.index+offset:] {
		if !n.comment && n.tag == tag {
			return c.move(n)
		}
	}
	return false
}

func elementCount(nodes []*node, tag string) int {
	count := 0
	for _, n := range nodes {
		if !n.comment && (tag == "" || n.tag == tag) {
			count++
		}
	}
	return count
}

func (c *Cursor) NumChildren() int {
	if c.current == nil {
		return 0
	}
	return elementCount(c.current.children, "")
}
func (c *Cursor) ChildrenByTag(tag string) int {
	if c.current == nil || tag == "" {
		return 0
	}
	return elementCount(c.current.children, tag)
}
func (c *Cursor) NumSiblings() int {
	if c.current == nil || c.current.parent == nil {
		return 0
	}
	return elementCount(c.current.parent.children[c.current.index+1:], "")
}

func (c *Cursor) ElementsByTag(query string) int {
	if c.root == nil || query == "" {
		return 0
	}
	nodes := []*node{c.root}
	if !strings.Contains(query, "/") {
		count := 0
		for len(nodes) > 0 {
			n := nodes[len(nodes)-1]
			nodes = nodes[:len(nodes)-1]
			if !n.comment && n.tag == query {
				count++
			}
			nodes = append(nodes, n.children...)
		}
		return count
	}
	parts := strings.Split(query, "/")
	if c.root.tag != parts[0] {
		return 0
	}
	for _, tag := range parts[1:] {
		var next []*node
		for _, n := range nodes {
			for _, child := range n.children {
				if !child.comment && child.tag == tag {
					next = append(next, child)
				}
			}
		}
		nodes = next
	}
	return len(nodes)
}

func (c *Cursor) DataType() (string, error) {
	if c.current == nil {
		return "", errors.New("no selected XML node")
	}
	if c.schema == "" || c.current.comment {
		return "", nil
	}
	if c.types == nil {
		types, err := readTypes(c.catalog, c.schema, c.codePage)
		if err != nil {
			return "", err
		}
		c.types = types
	}
	return c.types[c.current.tag], nil
}
