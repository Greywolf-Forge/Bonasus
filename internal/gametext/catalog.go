package gametext

import (
	"bonasusx5/internal/assets"
	"errors"
)

type Entry struct {
	Value, Gender, Plural string
	Source                assets.Source
}

type Catalog struct {
	entries      map[string]Entry
	ui           InterfaceText
	rawTemplates map[string][]uint16
	symbols      map[string]string
	font         FontSymbols
	links        LinkTags
	additions    int
}

func (c *Catalog) Add(key string, e Entry) error {
	if key == "" || e.Source.Path == "" {
		return errors.New("SDK text lacks a key or source")
	}
	if c.entries == nil {
		c.entries = make(map[string]Entry)
	}
	if _, ok := c.entries[key]; !ok {
		c.entries[key] = e
	}
	c.additions++
	return nil
}

func (c *Catalog) Entries() int   { return len(c.entries) }
func (c *Catalog) Additions() int { return c.additions }
func (c *Catalog) Lookup(key string) (Entry, bool) {
	e, ok := c.entries[key]
	if !ok {
		e, ok = c.ui.entries[key]
	}
	return e, ok
}

func (c *Catalog) Plain(key string) (string, error) { return c.objectValue(key, false) }

func (c *Catalog) ClearTranslations() {
	clear(c.entries)
	c.ui = InterfaceText{}

	clear(c.rawTemplates)
	c.additions = 0
}
