package lsystem

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type PlotFacts struct {
	Bonus, Improvement                            int
	ImprovementWorked, BonusWorked, BonusImproved bool
	Era, Style                                    func() (int, error)
	Irrigated                                     func() (bool, error)
}
type PlotGoals struct {
	Required, Extra []Reference
	MissingExtra    []string
}

func allowedGoal(attrs []AttributePayload, f PlotFacts, phase int) (bool, error) {
	return allowedPlotAttributes(attrs, f, phase, nil, DefinitionPrecision24)
}

func allowedPlotAttributes(attrs []AttributePayload, f PlotFacts, phase int, angle *float32, p DefinitionPrecision) (bool, error) {
	for _, a := range attrs {
		switch a.Class {
		case "Bonus", "Improvement", "Era", "ArtStyle":
			var id int
			var err error
			switch a.Class {
			case "Bonus":
				id = f.Bonus
			case "Improvement":
				id = f.Improvement
			case "Era":
				if f.Era == nil {
					return false, fmt.Errorf("missing plot era")
				}
				id, err = f.Era()
			case "ArtStyle":
				if f.Style == nil {
					return false, fmt.Errorf("missing plot style")
				}
				id, err = f.Style()
			}
			if err != nil {
				return false, err
			}
			if id == -1 && (a.Class == "Bonus" || a.Class == "Improvement") {
				if !a.AllowNone {
					return false, nil
				}
				continue
			}
			if id < 0 || id >= len(a.Mask) {
				return false, fmt.Errorf("plot %s ordinal %d outside %d", a.Class, id, len(a.Mask))
			}
			if !a.Mask[id] {
				return false, nil
			}
		case "Rotation":
			if angle != nil {
				ok, e := a.Rotation.MatchesAtPrecision(*angle, math.Float32frombits(0x3dcccccd), p)
				if !ok || e != nil {
					return ok, e
				}
			}
		case "RegionTest", "ScalarList":

		case "Scalar":
			var want bool
			switch strings.ToLower(a.Key) {
			case "bgoalonly":
				if phase == 1 {
					continue
				}
			case "bextragoalonly":
				if phase == 2 {
					continue
				}
			case "bnotbfs":
				if phase != 3 {
					continue
				}
			case "bdisable":
			case "bimprovementworkedonly":
				want = f.ImprovementWorked
			case "bbonusworkedonly":
				want = f.BonusWorked
			case "bbonusimprovedonly":
				want = f.BonusImproved
			case "birrigatedonly":
				if f.Irrigated == nil {
					return false, fmt.Errorf("missing irrigation query")
				}
				var e error
				want, e = f.Irrigated()
				if e != nil {
					return false, e
				}
			default:
				continue
			}
			v, e := scalarInteger(a.Value)
			if e != nil {
				return false, e
			}
			if (v != 0) != want {
				return false, nil
			}
		default:
			return false, fmt.Errorf("unknown plot goal attribute %q", a.Class)
		}
	}
	return true, nil
}

func (d *Definition) SelectPlotGoals(bonusName, improvementName string, f PlotFacts) (PlotGoals, error) {
	var g PlotGoals
	if f.Bonus == -1 && f.Improvement == -1 {
		return g, nil
	}
	name := func(id int, t string) (string, error) {
		if id == -1 {
			return "", nil
		}
		if t == "" {
			return "", fmt.Errorf("missing SDK type for ordinal %d", id)
		}
		return "goal:" + t, nil
	}
	bonus, e := name(f.Bonus, bonusName)
	if e != nil {
		return g, e
	}
	imp, e := name(f.Improvement, improvementName)
	if e != nil {
		return g, e
	}
	first := func(key string, phase int) (Reference, bool, error) {
		for _, r := range d.References[key] {
			ok, e := allowedGoal(d.Nodes[r.Node].Art[r.Ordinal].Attributes, f, phase)
			if e != nil {
				return Reference{}, false, e
			}
			if ok {
				return r, true, nil
			}
		}
		return Reference{}, false, nil
	}
	for _, key := range []string{imp, bonus} {
		if r, ok, e := first(key, 1); e != nil {
			return PlotGoals{}, e
		} else if ok {
			g.Required = append(g.Required, r)
		}
	}
	for _, r := range g.Required {
		for _, a := range d.Nodes[r.Node].Art[r.Ordinal].Attributes {
			if a.Class != "Scalar" || !strings.EqualFold(a.Key, "szExtra") {
				continue
			}
			q, ok, e := first(a.Value, 2)
			if e != nil {
				return PlotGoals{}, e
			}
			if ok {
				g.Extra = append(g.Extra, q)
			} else {
				g.MissingExtra = append(g.MissingExtra, a.Value)
			}
		}
	}
	return g, nil
}

func scalarInteger(raw string) (int32, error) {
	if !ascii(raw) {
		return 0, fmt.Errorf("unadmitted scalar value")
	}
	s := strings.TrimLeft(raw, " \t\r\n\v\f")
	n := 0
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		n++
	}
	base := 10
	digits := "0123456789"
	if n < len(s) && s[n] == '0' {
		base, digits = 8, "01234567"
		if n+2 < len(s) && (s[n+1] == 'x' || s[n+1] == 'X') && strings.ContainsRune("0123456789abcdefABCDEF", rune(s[n+2])) {
			base, digits = 16, "0123456789abcdefABCDEF"
			n += 2
		}
	}
	start := n
	for n < len(s) && strings.ContainsRune(digits, rune(s[n])) {
		n++
	}
	if n == start {
		return 0, nil
	}
	integer := s[start:n]
	if len(s) > 0 && s[0] == '-' {
		integer = "-" + integer
	}
	v, err := strconv.ParseInt(integer, base, 32)
	if err != nil {
		return 0, fmt.Errorf("unadmitted scalar integer: %w", err)
	}
	return int32(v), nil
}
