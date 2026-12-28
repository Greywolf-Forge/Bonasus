package lsystem

import (
	"fmt"
	"math"
	"strings"
)

type CityContext struct {
	NameKey    string
	Era, Style int
}

type CityAttributeSource struct {
	Era     func() (int, error)
	Style   func() (int, error)
	NameKey func() (string, error)
}

func cityDefinitionAllowed(attrs []AttributePayload, ctx CityContext, goal bool) (bool, error) {
	return cityDefinitionAllowedFrom(attrs, CityAttributeSource{
		Era:     func() (int, error) { return ctx.Era, nil },
		Style:   func() (int, error) { return ctx.Style, nil },
		NameKey: func() (string, error) { return ctx.NameKey, nil },
	}, goal)
}

func cityDefinitionAllowedFrom(attrs []AttributePayload, source CityAttributeSource, goal bool) (bool, error) {
	for _, a := range attrs {
		switch a.Class {
		case "Era", "ArtStyle":
			read := source.Era
			if a.Class == "ArtStyle" {
				read = source.Style
			}
			if read == nil {
				return false, fmt.Errorf("City %s lacks its reached SDK getter", a.Class)
			}
			id, err := read()
			if err != nil {
				return false, err
			}
			if id < 0 || id >= len(a.Mask) {
				return false, fmt.Errorf("City %s ordinal %d outside current domain %d", a.Class, id, len(a.Mask))
			}
			if !a.Mask[id] {
				return false, nil
			}
		case "Scalar":
			if strings.EqualFold(a.Key, "bGoalOnly") {
				x, err := scalarInteger(a.Value)
				if err != nil {
					return false, err
				}
				if x != 0 && !goal {
					return false, nil
				}
			}
		case "ScalarList":
			equal := strings.EqualFold(a.Key, "szWithCityNameEqualTo")
			if !equal && !strings.EqualFold(a.Key, "szWithCityNameNotEqualTo") {
				continue
			}
			if source.NameKey == nil {
				return false, fmt.Errorf("City ScalarList lacks its reached NameKey getter")
			}
			name, err := source.NameKey()
			if err != nil {
				return false, err
			}
			member := false
			for _, word := range a.Values {

				if ascii(name) && strings.EqualFold(name, word) {
					member = true
					break
				}
			}
			if member != equal {
				return false, nil
			}
		case "Rotation", "Bonus", "Improvement", "RegionTest":

		default:
			return false, fmt.Errorf("unknown City definition attribute %q", a.Class)
		}
	}
	return true, nil
}

type CityBuilding struct {
	Type    int32
	LSystem string
}

type CityGoal struct {
	Reference
	Building int32
	Priority float32
}

type CityGoals struct {
	HasSpecialLayout bool
	Goals            []CityGoal
	Unbound          []int32
}

func (d *Definition) SelectCityGoals(buildings []CityBuilding, ctx CityContext, visibility func(int32) (float32, error)) (CityGoals, error) {
	return d.selectCityGoals(len(buildings),
		func(i int) int32 { return buildings[i].Type },
		func(i int, _ int32) (string, error) { return buildings[i].LSystem, nil },
		CityAttributeSource{
			Era:     func() (int, error) { return ctx.Era, nil },
			Style:   func() (int, error) { return ctx.Style, nil },
			NameKey: func() (string, error) { return ctx.NameKey, nil },
		}, visibility, nil)
}

func (d *Definition) SelectCityGoalsFrom(
	buildings []int32, label func(int32) (string, error), source CityAttributeSource,
	visibility func(int32) (float32, error), unbound func(int32) error,
) (CityGoals, error) {
	return d.selectCityGoals(len(buildings),
		func(i int) int32 { return buildings[i] },
		func(_ int, id int32) (string, error) {
			if label == nil {
				return "", fmt.Errorf("building %d has no reached LSystem label getter", id)
			}
			return label(id)
		}, source, visibility,
		func(id int32) error {
			if unbound == nil {
				return fmt.Errorf("building %d reached an unavailable LSystem diagnostic", id)
			}
			return unbound(id)
		})
}

func (d *Definition) selectCityGoals(count int, id func(int) int32, label func(int, int32) (string, error), source CityAttributeSource, visibility func(int32) (float32, error), unbound func(int32) error) (CityGoals, error) {
	if d == nil {
		return CityGoals{}, fmt.Errorf("City goals lack their retained definition")
	}
	p := d.Geometry.Precision
	if !p.valid() {
		return CityGoals{}, fmt.Errorf("City goals require an active precision profile")
	}
	var out CityGoals
	var keys []float32
	for index := 0; index < count; index++ {
		b := CityBuilding{Type: id(index)}
		if b.Type < 0 {
			return CityGoals{}, fmt.Errorf("negative SDK building ordinal %d", b.Type)
		}
		name, err := label(index, b.Type)
		if err != nil {
			return CityGoals{}, err
		}
		b.LSystem = name
		found := false
		for _, ref := range d.References["building:"+b.LSystem] {
			ok, err := cityDefinitionAllowedFrom(d.Nodes[ref.Node].Art[ref.Ordinal].Attributes, source, true)
			if err != nil {
				return CityGoals{}, err
			}
			if !ok {
				continue
			}
			v := d.Geometry.Nodes[ref.Node].Dimensions
			if v.Width < 0 || v.Height < 0 {
				return CityGoals{}, fmt.Errorf("building %d has unresolved node dimensions", b.Type)
			}
			if visibility == nil {
				return CityGoals{}, fmt.Errorf("building %d has no visibility getter", b.Type)
			}
			visibilityValue, err := visibility(b.Type)
			if err != nil {
				return CityGoals{}, err
			}
			if !finiteRegion(visibilityValue) {
				return CityGoals{}, fmt.Errorf("nonfinite building priority %d", b.Type)
			}
			area := float32(p.mul(float64(v.Width), float64(v.Height)))
			weighted := p.mul(float64(visibilityValue), float64(area))
			ordinal := p.mul(float64(b.Type), float64(math.Float32frombits(0x3a83126f)))
			key := float32(p.add(ordinal, weighted))
			out.Goals = append(out.Goals, CityGoal{ref, b.Type, key})
			if _, special := cityScalar(d.Nodes[ref.Node].Art[ref.Ordinal].Attributes, "szSpecialLayout"); special {
				out.HasSpecialLayout = true
			}
			keys = append(keys, key)
			found = true
			break
		}
		if !found {
			out.Unbound = append(out.Unbound, b.Type)
			if unbound != nil {
				if err := unbound(b.Type); err != nil {
					return CityGoals{}, err
				}
			}
		}
	}
	order, err := RankCityGoalCandidates(keys)
	if err != nil {
		return CityGoals{}, err
	}
	goals := make([]CityGoal, len(order))
	for i, j := range order {
		goals[i] = out.Goals[j]
	}
	out.Goals = goals
	return out, nil
}

type CityBuildingArt struct {
	NIF, KFM string
	Scale    float32
	Animated bool
}
