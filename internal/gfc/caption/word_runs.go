package caption

import (
	"slices"
	"strings"
	"unicode/utf16"
)

type sourceSpan struct {
	tag, opening, closing string
	fontRole              int
	fontStyle             string
	color                 [4]uint8
	hasColor              bool
}

type WordStyle struct {
	FontRole   int
	FontStyle  string
	SymbolRole int
	Colors     [][4]uint8
}

func (a WordStyle) equal(b WordStyle) bool {
	return a.FontRole == b.FontRole && a.FontStyle == b.FontStyle && a.SymbolRole == b.SymbolRole && slices.Equal(a.Colors, b.Colors)
}

type WordRun struct {
	Text                 string
	PlainStart, PlainEnd int
	Style                WordStyle
}
type wordCapture struct {
	runs     []WordRun
	units    int
	endStyle WordStyle
}

func (c *wordCapture) text(part string, active []sourceSpan, symbolRole int) {
	if part == "" {
		return
	}
	style := captureWordStyle(active, symbolRole)
	n := len(utf16.Encode([]rune(part)))
	if len(c.runs) > 0 && c.runs[len(c.runs)-1].Style.equal(style) {
		last := &c.runs[len(c.runs)-1]
		last.Text += part
		last.PlainEnd += n
	} else {
		c.runs = append(c.runs, WordRun{Text: part, PlainStart: c.units, PlainEnd: c.units + n, Style: style})
	}
	c.units += n
}

func captureWordStyle(active []sourceSpan, symbolRole int) WordStyle {
	style := WordStyle{FontRole: -1, SymbolRole: symbolRole}
	for _, span := range active {
		switch span.tag {
		case "font":
			style.FontRole, style.FontStyle = span.fontRole, span.fontStyle
		case "b", "i":
			if !strings.Contains(style.FontStyle, span.tag) {
				style.FontStyle += span.tag
			}
		}
		if span.hasColor {
			style.Colors = append(style.Colors, span.color)
		}
	}

	if strings.Contains(style.FontStyle, "b") && strings.Contains(style.FontStyle, "i") {
		style.FontStyle = "bi"
	}
	return style
}

type WordSource struct {
	Runs     []WordRun
	Plain    string
	EndStyle WordStyle
}

func CaptureWordSource(text string) WordSource {
	var capture wordCapture
	_, plain := formatStyledCapture(text, 1, false, nil, nil, nil, nil, colorAsWritten, &capture)
	return WordSource{Runs: capture.runs, Plain: plain, EndStyle: capture.endStyle}
}

func CaptureWordRuns(text string) ([]WordRun, string) {
	source := CaptureWordSource(text)
	return source.Runs, source.Plain
}

type WordAtom struct {
	Run, UnitIndex        int
	Unit                  uint16
	HardBreak, Checkpoint bool
}

func WordAtoms(runs []WordRun) []WordAtom {
	var atoms []WordAtom
	for run, row := range runs {
		for index, unit := range utf16.Encode([]rune(row.Text)) {
			atoms = append(atoms, WordAtom{Run: run, UnitIndex: index, Unit: unit, HardBreak: unit == '\n', Checkpoint: unit == ' ' || unit == '\t'})
		}
	}
	return atoms
}
