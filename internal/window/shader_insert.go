//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "strings"

type shaderEdit struct {
	at, remove int
	text       string
}

func insertAt(at int, text string) shaderEdit { return shaderEdit{at: at, text: text} }

func editShaderText(code string, edits ...shaderEdit) string {
	size := len(code)
	for i, e := range edits {
		size += len(e.text) - e.remove
		for j := i; j > 0 && edits[j-1].at > edits[j].at; j-- {
			edits[j-1], edits[j] = edits[j], edits[j-1]
		}
	}
	var b strings.Builder
	b.Grow(size)
	prev := 0
	for _, e := range edits {
		b.WriteString(code[prev:e.at])
		b.WriteString(e.text)
		prev = e.at + e.remove
	}
	b.WriteString(code[prev:])
	return b.String()
}
