// SPDX-License-Identifier: MIT
package nap

func (g *CurrentGlobe) FirstCapBaselineRadius() (float32, error) {
	if g == nil || g.self != g || g.retirementAttempted || g.retired {
		return 0, unsupportedCurrent("Globe first cap baseline requires its live published owner")
	}
	if err := g.Ready(); err != nil {
		return 0, err
	}
	if g.caps[0] == nil {
		return 0, unsupportedCurrent("Globe first cap baseline reached a missing physical cap")
	}
	return g.caps[0].baseline.radius, nil
}
