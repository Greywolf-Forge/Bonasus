// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
)

type particleGravityFrame struct {
	capturedData      nap.CurrentParticleDataReference
	record            int32
	index             uint16
	descriptionCursor uint32
	positionCursor    uint32
	remaining         uint32
	phase             string
	direction         [3]float32
	radial            [3]float32
	K                 float32
}

type particleGravityPrefixError struct {
	cause error
	frame *particleGravityFrame
}

func (e *particleGravityPrefixError) Error() string {
	return fmt.Sprintf("NiPSysGravityModifier%d %s particle%d: %v", e.frame.record, e.frame.phase, e.frame.index, e.cause)
}
func (e *particleGravityPrefixError) Unwrap() error { return e.cause }

func gravityDecayFactor(argument float64) (particlemath.GravityRegister, error) {
	if math.IsNaN(argument) || math.IsInf(argument, 0) || argument > 256 {
		return particlemath.GravityRegister{}, fmt.Errorf("Gravity exp argument outside finite decay or qualified growth: %g", argument)
	}
	factor := particlemath.GravityExpRegister(argument)
	if !factor.Finite() {
		return particlemath.GravityRegister{}, errors.New("Gravity lacks a finite PC24 exp result")
	}
	return factor, nil
}

func (frame *particleGravityFrame) reg(phase string, op byte, a particlemath.GravityRegister, b float64) (particlemath.GravityRegister, error) {
	frame.phase = phase
	var value particlemath.GravityRegister
	switch op {
	case '*':
		value = a.Mul(b)
	case '+':
		value = a.Add(b)
	default:
		return value, errors.New("unknown Gravity register operation")
	}
	if value.NaN() {
		return value, fmt.Errorf("Gravity invalid register operation %c", op)
	}
	return value, nil
}

func gravityCurrentFP(op byte, a, b float64) (float64, error) {
	if math.IsNaN(a) || math.IsNaN(b) {
		return 0, errors.New("Gravity consumes NaN outside its FP profile")
	}
	ai, bi := math.IsInf(a, 0), math.IsInf(b, 0)
	switch op {
	case '+':
		if !ai && !bi {
			return pc24.Add(a, b), nil
		}
		if ai && bi && math.Signbit(a) != math.Signbit(b) {
			return 0, errors.New("Gravity reaches opposite infinities in ADD")
		}
		return a + b, nil
	case '-':
		if !ai && !bi {
			return pc24.Sub(a, b), nil
		}
		if ai && bi && math.Signbit(a) == math.Signbit(b) {
			return 0, errors.New("Gravity reaches equal infinities in SUB")
		}
		return a - b, nil
	case '*':
		if !ai && !bi {
			return pc24.Mul(a, b), nil
		}
		if ai && b == 0 || bi && a == 0 {
			return 0, errors.New("Gravity reaches zero times infinity")
		}
		return a * b, nil
	default:
		return 0, errors.New("Gravity lacks a selected FP operation")
	}
}

func (frame *particleGravityFrame) fp(phase string, op byte, a, b float64) (float64, error) {
	frame.phase = phase
	return gravityCurrentFP(op, a, b)
}

func gravityCurrentFiniteVector(v [3]float32) bool {
	return finiteBirth(v[0]) && finiteBirth(v[1]) && finiteBirth(v[2])
}

func (frame *particleGravityFrame) normalize(phase string) error {
	frame.phase = phase
	if !gravityCurrentFiniteVector(frame.direction) {
		return errors.New("Gravity reaches Normalize outside its finite helper domain")
	}
	frame.direction = meshNormalizeExact(frame.direction)
	return nil
}

func (e *ParticleInstance) updateCurrentGravity(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleGravity(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleGravity(record int32, operand particleDataOperand, at float32) (returned error) {
	frame := &particleGravityFrame{capturedData: operand.physical, record: record, phase: "gravity data"}
	defer func() {
		if returned != nil {
			returned = &particleGravityPrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := operand.borrow()
	if err != nil {
		return err
	}
	if data.Active == 0 {
		return nil
	}
	frame.phase = "gravity modifier"
	gravity, err := operand.gravityForUpdate(e, record)
	if err != nil {
		return err
	}
	if operand.values == nil && gravity.observed {
		return errors.New("Gravity Object is a detached observation")
	}
	if !operand.gravityHasObject(gravity) {
		return nil
	}

	frame.phase = "gravity object"
	object, err := operand.gravityObjectWorld(e, gravity)
	if err != nil {
		return err
	}
	frame.phase = "gravity target"
	target, err := e.currentModifierTarget(record)
	if err != nil {
		return err
	}
	frame.phase = "gravity check target"
	if !target.present {
		return errors.New("Gravity Target.World reaches a NULL System")
	}
	system, err := operand.gravityTargetWorld(e, gravity, target)
	if err != nil {
		return err
	}
	frame.phase = "gravity check scale"
	if system.Scale == 0 {
		object, system, err = e.collapsedModifierFrames(operand.plotSystem(), gravity.object, gravity.observedObject, target)
		if err != nil {
			return err
		}
	}
	magnitude := math.Float32bits(system.Scale) & 0x7fffffff
	if magnitude > 0 && magnitude <= 0x00200000 {
		return errors.New("Gravity reaches Inverse outside its finite reciprocal Scale/FST32 helper domain")
	}
	inverse, err := lsystem.InverseInstanceTransform(system, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	frame.phase = "gravity relative transform"
	relative, err := lsystem.ComposeInstanceTransform(inverse, object, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	origin := relative.Translation
	frame.phase = "gravity rotation"
	for _, lane := range relative.Rotation {
		if !finiteBirth(lane) {
			return errors.New("Gravity reaches Rotate with nonfinite rotation")
		}
	}
	axis := gravity.axis
	if !gravityCurrentFiniteVector(axis) {
		return errors.New("Gravity reaches Rotate with nonfinite Axis")
	}
	frame.direction = lsystem.RotateInstanceVector(relative.Rotation, axis, lsystem.DefinitionPrecision24)
	if err := frame.normalize("gravity normalize axis"); err != nil {
		return err
	}
	frame.phase = "gravity strength"
	strength := gravity.strength
	if !finiteBirth(strength) {
		return errors.New("Gravity Strength exceeds its finite external profile")
	}
	frame.phase = "gravity force type"
	forceType := gravity.forceType
	wideK, err := frame.fp("gravity scale force", '*', float64(strength), float64(math.Float32frombits(0x3fcccccd)))
	if err != nil {
		return err
	}
	frame.phase = "gravity count"
	frame.remaining = uint32(data.Active)
	frame.phase = "gravity round force"
	frame.K = float32(wideK)
	if forceType != 0 && forceType != 1 {
		return nil
	}
	spherical := forceType == 1
	decayRead, decayBranch := "gravity plane decay input", "gravity check plane decay"
	turbRead, turbBranch := "gravity plane turbulence input", "gravity check plane turbulence"
	if spherical {
		decayRead, decayBranch = "gravity radial decay input", "gravity check radial decay"
		turbRead, turbBranch = "gravity radial turbulence input", "gravity check radial turbulence"
	}
	frame.phase = decayRead
	decay := gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	if decay != 0 {
		frame.phase = decayBranch
		if !spherical {
			return e.gravityCurrentPlanarDecayTurbulence(frame, gravity, data, origin, at)
		}
		return e.gravityCurrentSpherical(frame, gravity, data, origin, at)
	}
	frame.phase = turbRead
	turbulence := gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	if turbulence != 0 {
		frame.phase = turbBranch
		if !spherical {
			return e.gravityCurrentPlanarDecayTurbulence(frame, gravity, data, origin, at)
		}
		return e.gravityCurrentSpherical(frame, gravity, data, origin, at)
	}

	var descriptions []nap.NIFParticleDescription
	var positions []nap.NIFVec3
	if spherical {
		frame.phase = "gravity radial descriptions"
		descriptions = data.Descriptions
		frame.phase = "gravity radial positions"
		positions = data.Positions
		frame.phase = "gravity radial count"
	} else {
		frame.phase = "gravity plane descriptions"
		descriptions = data.Descriptions
		frame.phase = "gravity plane count"
	}
	if frame.remaining == 0 {
		return nil
	}
	for frame.remaining != 0 {
		frame.index = uint16(frame.descriptionCursor)
		if spherical {
			if err := frame.displacement(positions, origin); err != nil {
				return err
			}
			frame.phase = "gravity next radial description"
			frame.descriptionCursor++
			frame.phase = "gravity radial time"
		} else {
			frame.phase = "gravity plane time"
		}
		if !finiteBirth(at) {
			return errors.New("Gravity Time exceeds its finite external profile")
		}
		if spherical {
			frame.phase = "gravity next radial position"
			frame.positionCursor++
			frame.phase = "gravity radial remaining"
		} else {
			frame.phase = "gravity next plane description"
			frame.descriptionCursor++
			frame.phase = "gravity plane remaining"
		}
		frame.remaining--
		if err := frame.velocity(descriptions, at, spherical); err != nil {
			return err
		}

	}
	return nil
}

func (frame *particleGravityFrame) displacement(positions []nap.NIFVec3, origin [3]float32) error {
	phases := [3][3]string{
		{"gravity position x", "gravity offset x", "gravity round offset x"},
		{"gravity position y", "gravity offset y", "gravity round offset y"},
		{"gravity position z", "gravity offset z", "gravity round offset z"},
	}
	for axis := range 3 {
		frame.phase = phases[axis][0]
		g := float64(origin[axis])
		if math.IsNaN(g) {
			return errors.New("Gravity consumes NaN in its local G")
		}
		frame.phase = phases[axis][1]
		if uint64(frame.positionCursor) >= uint64(len(positions)) {
			return errors.New("Gravity Position lacks reached storage")
		}
		var value float32
		switch axis {
		case 0:
			value = positions[frame.positionCursor].X
		case 1:
			value = positions[frame.positionCursor].Y
		case 2:
			value = positions[frame.positionCursor].Z
		}
		if !finiteBirth(value) {
			return errors.New("Gravity Position exceeds its finite external profile")
		}
		delta, err := gravityCurrentFP('-', g, float64(value))
		if err != nil {
			return err
		}
		frame.phase = phases[axis][2]
		frame.direction[axis] = float32(delta)
	}
	return frame.normalize("gravity normalize radius")
}

func (frame *particleGravityFrame) velocity(descriptions []nap.NIFParticleDescription, at float32, spherical bool) error {
	phases := [13]string{
		"plane force last update", "plane force factor", "plane force scale x", "plane force scale y", "plane force round y", "plane force scale z", "plane force round z",
		"plane force read x", "plane force write x", "plane force read y", "plane force write y", "plane force read z", "plane force write z",
	}
	if spherical {
		phases = [13]string{
			"radial force last update", "radial force factor", "radial force scale x", "radial force scale y", "radial force round y", "radial force scale z", "radial force round z",
			"radial force read x", "radial force write x", "radial force read y", "radial force write y", "radial force read z", "radial force write z",
		}
	}
	frame.phase = phases[0]
	if int(frame.index) >= len(descriptions) {
		return errors.New("Gravity LastUpdate lacks reached Description storage")
	}
	description := &descriptions[frame.index]
	last := description.LastUpdate
	if !finiteBirth(last) {
		return errors.New("Gravity LastUpdate exceeds its finite external profile")
	}
	delta, err := gravityCurrentFP('-', float64(at), float64(last))
	if err != nil {
		return err
	}
	factor, err := frame.fp(phases[1], '*', delta, float64(frame.K))
	if err != nil {
		return err
	}
	x, err := frame.fp(phases[2], '*', float64(frame.direction[0]), factor)
	if err != nil {
		return err
	}
	yWide, err := frame.fp(phases[3], '*', float64(frame.direction[1]), factor)
	if err != nil {
		return err
	}
	frame.phase = phases[4]
	y := float32(yWide)
	zWide, err := frame.fp(phases[5], '*', float64(frame.direction[2]), factor)
	if err != nil {
		return err
	}
	frame.phase = phases[6]
	z := float32(zWide)

	frame.phase = phases[7]
	vx := description.Velocity.X
	if !finiteBirth(vx) {
		return errors.New("Gravity Velocity.X exceeds its finite external profile")
	}
	nextX, err := gravityCurrentFP('+', x, float64(vx))
	if err != nil {
		return err
	}
	frame.phase = phases[8]
	description.Velocity.X = float32(nextX)
	frame.phase = phases[9]
	vy := description.Velocity.Y
	if !finiteBirth(vy) {
		return errors.New("Gravity Velocity.Y exceeds its finite external profile")
	}
	nextY, err := gravityCurrentFP('+', float64(y), float64(vy))
	if err != nil {
		return err
	}
	frame.phase = phases[10]
	description.Velocity.Y = float32(nextY)
	frame.phase = phases[11]
	vz := description.Velocity.Z
	if !finiteBirth(vz) {
		return errors.New("Gravity Velocity.Z exceeds its finite external profile")
	}
	nextZ, err := gravityCurrentFP('+', float64(z), float64(vz))
	if err != nil {
		return err
	}
	frame.phase = phases[12]
	description.Velocity.Z = float32(nextZ)
	return nil
}
