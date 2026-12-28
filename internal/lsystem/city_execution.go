package lsystem

import (
	"fmt"
	"math"
	"strings"
)

type CityLayout struct {
	Definition           *Definition
	Context              CityContext
	Attributes           *CityAttributeSource
	Pose                 CityRootPose
	Placement            CityNodePlacementContext
	ProductionWateriness float32
	GenericCount         int32
	Draw                 func(uint16) uint16
	SeedRoot             func() error
	Generic              func(*Instance, ArtRefDefinition, func()) error
	Building             func(*Instance, CityGoal, ArtRefDefinition) (bool, error)
	Special              *CitySpecialSources
}

func (c CityLayout) definitionAllowed(attrs []AttributePayload, goal bool) (bool, error) {
	if c.Attributes != nil {
		return cityDefinitionAllowedFrom(attrs, *c.Attributes, goal)
	}
	return cityDefinitionAllowed(attrs, c.Context, goal)
}

func cityScalar(attrs []AttributePayload, key string) (string, bool) {
	for _, a := range attrs {
		if a.Class == "Scalar" && strings.EqualFold(a.Key, key) {
			return a.Value, true
		}
	}
	return "", false
}
func cityFlag(attrs []AttributePayload, key string) (bool, error) {
	value, ok := cityScalar(attrs, key)
	if !ok {
		return false, nil
	}
	v, e := scalarInteger(value)
	return v != 0, e
}
func cityAngle(v float32, p DefinitionPrecision) (float32, error) {
	x := float64(v)
	if x < -1 || x > 1 || !finiteRegion(v) {
		return 0, fmt.Errorf("invalid City rotation coefficient %g", v)
	}
	return float32(math.Atan2(p.sqrt(p.mul(p.add(1, x), p.sub(1, x))), x)), nil
}
func cityRotationsAllowed(attrs []AttributePayload, angle float32, p DefinitionPrecision) (bool, error) {
	for _, a := range attrs {
		if a.Class != "Rotation" {
			continue
		}
		ok, e := a.Rotation.MatchesAtPrecision(angle, math.Float32frombits(0x3dcccccd), p)
		if !ok || e != nil {
			return ok, e
		}
	}
	return true, nil
}

func (c CityLayout) Generate(pool *InstancePool, plan CityGoals) (*InstanceOwner, error) {
	if c.Definition == nil || c.Draw == nil || c.SeedRoot == nil || c.Generic == nil || c.Building == nil {
		return nil, fmt.Errorf("incomplete City layout input")
	}
	graph, err := NewInstanceOwner(c.Definition, pool)
	if err != nil {
		return nil, err
	}
	if _, err := c.NewRoot(graph); err != nil {
		return graph, err
	}
	if err := c.SeedRoot(); err != nil {
		return graph, err
	}
	if err := graph.SetFrontierEnabled(true); err != nil {
		return graph, err
	}
	remaining := int32(uint32(c.GenericCount) * 2)
	return graph, c.GenerateOn(graph, plan, &remaining)
}

func (c CityLayout) NewRoot(graph *InstanceOwner) (*Instance, error) {
	if graph == nil || c.Definition == nil || c.Draw == nil || graph.definition != c.Definition {
		return nil, fmt.Errorf("City root requires its actual owner and borrowed definition")
	}
	return graph.NewRoot(c.Definition.Geometry.Root, nil, c.instancePriority)
}

func (c CityLayout) instancePriority(i *Instance) (float32, error) {
	d := c.Definition
	input := InstanceFootprintInput{d.Geometry.Nodes[i.Definition].Dimensions, i.Transform}
	value, err := EvaluateCityPriority(input, d.Nodes[i.Definition].Attributes, c.Draw, d.Geometry.Precision)
	return value.Priority, err
}

func (c CityLayout) GenerateOn(graph *InstanceOwner, plan CityGoals, remaining *int32) error {
	return c.GenerateOnWithGoals(graph, func(visit func(CityGoal) error) error {
		for _, goal := range plan.Goals {
			if err := visit(goal); err != nil {
				return err
			}
		}
		return nil
	}, remaining)
}

func (c CityLayout) GenerateOnWithGoals(graph *InstanceOwner, goals func(func(CityGoal) error) error, remaining *int32) error {
	if graph == nil {
		return fmt.Errorf("City layout requires its retained instance owner")
	}
	if graph.failure != nil {
		return graph.failure
	}
	if c.Definition == nil || c.Draw == nil || c.Generic == nil || c.Building == nil || goals == nil || remaining == nil || graph.definition != c.Definition {
		return fmt.Errorf("City layout lacks its actual owner definition or callbacks")
	}
	if err := graph.admit(graph.Root); err != nil {
		return err
	}
	if graph.enabled && !graph.Root.Listed {
		return fmt.Errorf("City layout reached its root before frontier registration")
	}
	d := c.Definition
	p := d.Geometry.Precision
	dims := func(i *Instance) DefinitionDimensions { return d.Geometry.Nodes[i.Definition].Dimensions }
	input := func(i *Instance) InstanceFootprintInput { return InstanceFootprintInput{dims(i), i.Transform} }
	instancePriority := c.instancePriority
	blocked := func(i *Instance) (bool, error) { return EvaluateCityNodeBlocked(input(i), c.Placement) }
	var special citySpecialPoints
	phase := func(after bool) error {
		return goals(func(goal CityGoal) error {
			art := d.Nodes[goal.Node].Art[goal.Ordinal]
			selected, e := cityFlag(art.Attributes, "bLayoutAfterGenerics")
			if e != nil {
				return e
			}
			if selected != after {
				return nil
			}
			if layout, ok := cityScalar(art.Attributes, "szSpecialLayout"); ok {
				if c.Special == nil {
					return fmt.Errorf("City special layout %q requires reached placement producer", layout)
				}
				if _, e := special.execute(c, layout, goal, art, graph, instancePriority, func(i *Instance) (bool, error) { return c.applyBuilding(i, goal, art, blocked) }); e != nil {
					return e
				}
				return nil
			}
			native := InstanceGoal{Definition: goal.Node, Payload: [3]uint32{uint32(goal.Ordinal), uint32(goal.Building), math.Float32bits(goal.Priority)}}
			goalDimensions := d.Geometry.Nodes[goal.Node].Dimensions
			_, e = graph.SearchGoal(native, InstanceGoalPolicy{
				InstancePriority: instancePriority,
				ProductionPriority: func(_ *Instance, prod int, _ InstanceGoal) (float32, error) {
					tos := d.Bindings.Productions[prod].To
					children := make([]CityGoalProductionChild, len(tos))
					for j, to := range tos {
						children[j] = CityGoalProductionChild{to.Node, d.Geometry.Nodes[to.Node].Dimensions}
					}
					return EvaluateCityGoalProductionPriority(goal.Node, goalDimensions, goal.Priority, children, c.Draw, p)
				},
				Explore: func(i *Instance, _ InstanceGoal) (bool, error) {
					return EvaluateCityGoalExplore(input(i), goalDimensions, art.Attributes, p)
				},
				ApplyProduction: func(_ *Instance, prod int, _ InstanceGoal) (bool, error) {
					return c.definitionAllowed(d.Productions[prod].Attributes, true)
				},
				Finalize: func(i *Instance, _ InstanceGoal) (bool, error) {
					return c.applyBuilding(i, goal, art, blocked)
				},
			})
			if e != nil {
				return e
			}
			return nil
		})
	}
	if err := phase(false); err != nil {
		return err
	}
	err := graph.Execute(InstanceExecutionPolicy{
		InstancePriority: instancePriority,
		ProductionPriority: func(*Instance, int) (float32, error) {
			return float32(p.mul(float64(c.Draw(65535)), float64(math.Float32frombits(0x37800080)))), nil
		},
		AllowsProduction: func(*Instance, int) (bool, error) { return true, nil },
		ApplyProduction: func(i *Instance, production int) (bool, error) {
			children := make([]DefinitionDimensions, len(i.Children))
			for j, child := range i.Children {
				children[j] = dims(child)
			}
			return EvaluateCityProductionApplication(d.Productions[production].Attributes, c.Context, dims(i), children, c.ProductionWateriness, p, func(j int) (bool, error) { return blocked(i.Children[j]) })
		},
		Finalize: func(i *Instance) (bool, error) {
			denied, e := blocked(i)
			if e != nil || denied {
				return false, e
			}
			refs := d.Nodes[i.Definition].Art
			var candidates []int
			for j, a := range refs {
				if a.Group != "generic" {
					continue
				}
				ok, e := c.genericAllowed(i, a)
				if e != nil {
					return false, e
				}
				if ok {
					candidates = append(candidates, j)
				}
			}
			if len(candidates) == 0 {
				return false, nil
			}

			chosen := candidates[c.Draw(uint16(len(candidates)))]
			i.Applied = true
			i.Application = [4]uint32{uint32(i.Definition) + 1, uint32(chosen), ^uint32(0), 0x3f800000}
			if err := c.Generic(i, refs[chosen], func() {

				v := dims(i)
				area := p.mul(float64(v.Width), float64(v.Height))
				whole, fraction := math.Modf(area)
				if fraction > 0.5 {
					whole++
				}
				*remaining = int32(uint32(*remaining) - uint32(int64(whole)))
			}); err != nil {
				return false, err
			}
			return true, nil
		},
		Stop: func(*InstanceOwner) (bool, error) { return *remaining <= 0, nil },
	})
	if err != nil {
		return err
	}
	if err := phase(true); err != nil {
		return err
	}
	return nil
}
func (c CityLayout) genericAllowed(i *Instance, art ArtRefDefinition) (bool, error) {
	p := c.Definition.Geometry.Precision
	for _, a := range art.Attributes {
		switch a.Class {
		case "Rotation":
			angle, e := cityAngle(i.Transform.Rotation[0], p)
			if e != nil {
				return false, e
			}
			ok, e := a.Rotation.MatchesAtPrecision(angle, math.Float32frombits(0x3dcccccd), p)
			if !ok || e != nil {
				return ok, e
			}
		case "Era", "ArtStyle":
			id := c.Context.Era
			if a.Class == "ArtStyle" {
				id = c.Context.Style
			}
			if id < 0 || id >= len(a.Mask) {
				return false, fmt.Errorf("City generic %s %d outside mask", a.Class, id)
			}
			if !a.Mask[id] {
				return false, nil
			}
		}
	}
	return true, nil
}
func (c CityLayout) applyBuilding(i *Instance, g CityGoal, a ArtRefDefinition, blocked func(*Instance) (bool, error)) (bool, error) {
	p := c.Definition.Geometry.Precision
	angle, e := cityAngle(i.Transform.Rotation[0], p)
	if e != nil {
		return false, e
	}
	ok, e := cityRotationsAllowed(a.Attributes, angle, p)
	if !ok || e != nil {
		return ok, e
	}
	noWater, e := cityFlag(a.Attributes, "bNoWaterTest")
	if e != nil {
		return false, e
	}
	if !noWater {
		denied, e := blocked(i)
		if e != nil || denied {
			return false, e
		}
	}
	return c.Building(i, g, a)
}

func CityScalarBool(attrs []AttributePayload, key string) (bool, error) { return cityFlag(attrs, key) }
func CityScalarInt(attrs []AttributePayload, key string, fallback int32) (int32, error) {
	if value, ok := cityScalar(attrs, key); ok {
		return scalarInteger(value)
	}
	return fallback, nil
}
func CityScalarNumber(attrs []AttributePayload, key string, fallback float32) (float32, error) {
	if value, ok := cityScalar(attrs, key); ok {
		return definitionNumber(value)
	}
	return fallback, nil
}
func CityScalarText(attrs []AttributePayload, key string) (string, bool) {
	return cityScalar(attrs, key)
}
