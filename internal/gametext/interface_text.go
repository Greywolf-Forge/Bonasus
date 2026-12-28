// SPDX-License-Identifier: MIT

package gametext

import "bonasusx5/internal/assets"

const interfacePrefix = "TXT_KEY_BONASUS_"

type InterfaceText struct {
	entries map[string]Entry
}

func (c *Catalog) InterfaceText() InterfaceText {
	if c == nil {
		return InterfaceText{}
	}
	return c.ui
}

func (t InterfaceText) Text(name string) string {
	if e, ok := t.entries[interfacePrefix+name]; ok {
		return e.Value
	}
	if v, ok := english[name]; ok {
		return v
	}
	return interfacePrefix + name
}

func (c *Catalog) bindInterface(language string) {
	local := interfaceLanguages[language]
	t := InterfaceText{entries: make(map[string]Entry, len(english))}
	for name, fallback := range english {
		key := interfacePrefix + name
		if e, ok := c.entries[key]; ok {
			t.entries[key] = e
			continue
		}
		if value, ok := local[name]; ok {
			fallback = value
		}
		t.entries[key] = Entry{Value: fallback, Source: assets.Source{Layer: "Bonasus", Path: "interface_languages.go"}}
	}
	c.ui = t
}
