package lsystem

import (
	"fmt"
	"math"
	"math/big"

	"bonasusx5/internal/pc24"
)

func ComposeSceneWorldTransform(parent, local DefinitionTransform, p DefinitionPrecision) (DefinitionTransform, error) {
	if !p.valid() {
		return DefinitionTransform{}, fmt.Errorf("explicit scene world precision required")
	}

	if p == DefinitionPrecision24 {
		if result, ok := ComposeScenePC24(&parent, &local); ok {
			return result, nil
		}
	}
	if err := ValidateInstanceTransform(parent); err != nil {
		return DefinitionTransform{}, err
	}
	if err := ValidateInstanceTransform(local); err != nil {
		return DefinitionTransform{}, err
	}
	orders := sceneOrders
	return DefinitionTransform{
		Rotation:    nativeMultiplyRotationOrdered(parent.Rotation, local.Rotation, orders, p),
		Translation: nativeScaleTranslateVector(nativeRotateVector(parent.Rotation, local.Translation, p), parent.Scale, parent.Translation, [3]bool{false, true, true}, p),
		Scale:       float32(p.mul(float64(local.Scale), float64(parent.Scale))),
	}, nil
}

type SceneBound struct {
	Center [3]float32
	Radius float32
}

func validateSceneBound(b SceneBound) error {
	for _, v := range []float32{b.Center[0], b.Center[1], b.Center[2], b.Radius} {
		if !finiteRegion(v) {
			return fmt.Errorf("unadmitted scene bound")
		}
	}
	return nil
}

func TransformSceneBound(local SceneBound, world DefinitionTransform, p DefinitionPrecision) (SceneBound, error) {
	if !p.valid() {
		return SceneBound{}, fmt.Errorf("explicit scene bound precision required")
	}
	if err := validateSceneBound(local); err != nil {
		return SceneBound{}, err
	}
	if err := ValidateInstanceTransform(world); err != nil {
		return SceneBound{}, err
	}
	return SceneBound{Center: nativeScaleTranslateVector(nativeRotateVector(world.Rotation, local.Center, p), world.Scale, world.Translation, [3]bool{false, true, true}, p), Radius: float32(p.mul(float64(local.Radius), float64(world.Scale)))}, nil
}

func BillboardSceneBound(bound SceneBound, position [3]float32, p DefinitionPrecision) (SceneBound, error) {
	if !p.valid() {
		return SceneBound{}, fmt.Errorf("explicit scene bound precision required")
	}
	if err := validateSceneBound(bound); err != nil {
		return SceneBound{}, err
	}
	var square [3]float64
	for i, value := range position {
		if !finiteRegion(value) {
			return SceneBound{}, fmt.Errorf("unadmitted billboard position")
		}
		delta := p.sub(float64(bound.Center[i]), float64(value))
		square[i] = p.mul(delta, delta)
	}
	distance := p.sqrt(p.add(p.add(square[2], square[1]), square[0]))
	return SceneBound{Center: position, Radius: float32(p.add(distance, float64(bound.Radius)))}, nil
}

func MergeSceneBounds(current, incoming SceneBound, p DefinitionPrecision) (SceneBound, error) {
	if !p.valid() {
		return SceneBound{}, fmt.Errorf("explicit scene bound precision required")
	}
	if err := validateSceneBound(current); err != nil {
		return SceneBound{}, err
	}
	if err := validateSceneBound(incoming); err != nil {
		return SceneBound{}, err
	}
	var delta [3]float32
	for i := range delta {
		delta[i] = float32(p.sub(float64(current.Center[i]), float64(incoming.Center[i])))
	}
	term := func(i int) float64 { return p.mul(float64(delta[i]), float64(delta[i])) }
	distanceSquared := float32(p.add(p.add(term(0), term(2)), term(1)))
	radiusDeltaWide := p.sub(float64(incoming.Radius), float64(current.Radius))
	radiusDelta := float32(radiusDeltaWide)
	radiusSquared := p.mul(radiusDeltaWide, float64(radiusDelta))
	if float64(distanceSquared) <= radiusSquared {
		if radiusDelta < 0 {
			return current, nil
		}
		return incoming, nil
	}
	distance := p.sqrt(float64(distanceSquared))

	if distance > float64(float32(1e-6)) {
		weight := p.div(p.sub(distance, float64(radiusDelta)), p.add(distance, distance))
		for i := range delta {
			scaled := p.mul(float64(delta[i]), weight)
			if i != 0 {
				scaled = float64(float32(scaled))
			}
			current.Center[i] = float32(p.add(scaled, float64(incoming.Center[i])))
		}
	}
	current.Radius = float32(p.mul(p.add(p.add(distance, float64(current.Radius)), float64(incoming.Radius)), 0.5))
	return current, nil
}

func (p DefinitionPrecision) div(a, b float64) float64 {
	if p == DefinitionPrecision24 {

		if narrowPC24Operand(a) && narrowPC24Operand(b) && b != 0 {
			q := a / b
			bits := math.Float64bits(q)
			exp := (bits >> 52) & 0x7ff
			if exp != 0 && exp != 0x7ff && bits&((1<<29)-1) != 1<<28 {
				return pc24.Round(q)
			}
		}
		v, _ := new(big.Float).SetPrec(24).Quo(new(big.Float).SetFloat64(a), new(big.Float).SetFloat64(b)).Float64()
		return v
	}
	return a / b
}
func (p DefinitionPrecision) sqrt(v float64) float64 {
	if p == DefinitionPrecision24 {

		if v >= 0 && narrowPC24Operand(v) {
			return pc24.Sqrt(v)
		}
		a, _ := new(big.Float).SetPrec(24).Sqrt(new(big.Float).SetFloat64(v)).Float64()
		return a
	}
	return math.Sqrt(v)
}
