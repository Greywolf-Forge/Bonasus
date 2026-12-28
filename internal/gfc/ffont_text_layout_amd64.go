// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (g *ffontGenerated) layoutFresh(tree *nap.CurrentTree, input []uint16, origin nap.NIFVec3) error {
	if g == nil || g.flags != 4 || g.reserveEntered || g.destroyed {
		return errors.New("FFont layout requires the fresh flags4 caller")
	}
	f := g.font
	if err := f.requireReady(); err != nil {
		return err
	}
	if err := tree.RequireProcess(f.process.issuer); err != nil {
		return err
	}

	f.savedColor.X, f.savedColor.Y = g.initialColor.X, g.initialColor.Y
	f.savedColor.Z, f.savedColor.W = g.initialColor.Z, g.initialColor.W
	f.workingColor.X, f.workingColor.Y = g.initialColor.X, g.initialColor.Y
	f.workingColor.Z, f.workingColor.W = g.initialColor.Z, g.initialColor.W
	units := ffontTerminatedSpan(input)
	width, err := f.metrics.measure(units, f.spacing, true)
	if err != nil {
		return err
	}
	currentX, err := ffontInitialCenter(width)
	if err != nil {
		return err
	}
	g.lineCoord = .5

	if g.trailingSpaces != 0 {
		return errors.New("FFont fresh layout has no constructor-zero trailing-space word")
	}
	if f.metrics == nil || !f.metrics.imageWidthKnown {
		return errors.New("FFont layout reads unwritten image width")
	}
	invWidth := pc24.DivUint32(1, f.metrics.imageWidth)
	if !f.metrics.imageHeightKnown {
		return errors.New("FFont layout reads unwritten image height")
	}
	invHeight := pc24.DivUint32(1, f.metrics.imageHeight)
	count, err := countFFontQuads(units)
	if err != nil {
		return err
	}
	if err := g.reserveFresh(tree, count); err != nil {
		return err
	}
	for i := 0; i < len(units); i++ {
		if units[i] == '<' {
			consumed, err := f.applyLayoutTag(units[i:])
			if err != nil {
				return err
			}
			i += consumed
			if i >= len(units) {
				break
			}
		}
		unit := units[i]
		glyph, found := f.metrics.lookup(unit)
		if unit == '\n' {

			if !f.metrics.lineHeightKnown {
				return errors.New("FFont newline reads unwritten line height")
			}
			g.lineCoord = float32(ffontSub(float64(g.lineCoord), float64(f.metrics.lineHeight)))
			width, err := f.metrics.measure(units[i+1:], f.spacing, true)
			if err != nil {
				return err
			}
			currentX = ffontLineCenter(width)
			continue
		}
		if unit == ' ' {
			g.trailingSpaces++
		} else {
			if !found {

				glyph, found = f.metrics.lookup(unit)
				if !found {
					unit = '?'
					glyph, found = f.metrics.lookup(unit)
				}
			}
			g.trailingSpaces = 0
			color, err := f.glyphColor(unit)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("FFont emission U+%04X has no reached physical metric", unit)
			}
			const emissionWords = ffontMetricU | ffontMetricV | ffontMetricWidth | ffontMetricVertical
			if glyph.known&emissionWords != emissionWords {
				return fmt.Errorf("FFont emission U+%04X reads unwritten metric words", unit)
			}
			if !f.metrics.quadHeightKnown {
				return errors.New("FFont emission reads unwritten quad height")
			}
			top := float32(ffontSub(float64(g.lineCoord), float64(glyph.vertical)))
			du := float32(ffontMul(float64(invWidth), float64(glyph.width)))
			dv := float32(ffontMul(float64(invHeight), float64(f.metrics.quadHeight)))
			if err := g.emitQuad(top, currentX, glyph.width, f.metrics.quadHeight, glyph.v, glyph.u, du, dv, color); err != nil {
				return err
			}
		}

		if !found || glyph.known&(ffontMetricWidth|ffontMetricSubtract) != ffontMetricWidth|ffontMetricSubtract {
			return fmt.Errorf("FFont advance U+%04X reads a missing or unwritten metric", unit)
		}
		advance := ffontAdd(float64(glyph.width), float64(f.spacing))
		advance = ffontSub(advance, float64(glyph.subtract))
		currentX = float32(ffontAdd(advance, float64(currentX)))
	}
	return g.finalize(tree, origin)
}

func ffontMul(a, b float64) float64 {
	if value, ok := pc24.QuietNaN(a, b); ok {
		return value
	}
	return pc24.Mul(a, b)
}
