// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type planarColliderState struct {
	parameters                     nap.NIFPlanarCollider
	contact                        [3]float32
	contactTime                    float32
	extent                         [2]float32
	plane                          [4]float32
	origin                         [3]float32
	rotation                       [9]float32
	previousObject, previousSystem lsystem.DefinitionTransform
}

type planarColliderGlobals struct {
	flags     uint32
	tolerance float32
}

func (g *planarColliderGlobals) correction() float32 {
	if g.flags&1 == 0 {
		g.flags |= 1

		g.tolerance = math.Float32frombits(0x35000000)
	}
	return g.tolerance
}

func newPlanarColliderState(origin [3]float32) planarColliderState {
	identity := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Translation: origin, Scale: 1}
	return planarColliderState{
		parameters: nap.NIFPlanarCollider{Bounce: 1, Width: 1, Height: 1,
			XAxis: nap.NIFVec3{X: 1}, YAxis: nap.NIFVec3{Y: 1}, SpawnModifier: -1, Manager: -1, Next: -1, Object: -1},
		contact: origin, extent: [2]float32{.5, .5}, plane: [4]float32{origin[0], origin[1], origin[2], 0},
		origin: origin, rotation: identity.Rotation, previousObject: identity, previousSystem: identity,
	}
}

func planarDot(a, b [3]float32) float64 {
	return pc24.Add(pc24.Add(pc24.Mul(float64(a[2]), float64(b[2])), pc24.Mul(float64(a[1]), float64(b[1]))), pc24.Mul(float64(a[0]), float64(b[0])))
}

func planarFinite(values ...float32) bool {
	for _, v := range values {
		if !finiteBirth(v) {
			return false
		}
	}
	return true
}

type particlePlanarPrefixError struct {
	phase string
	err   error
}

func (e *particlePlanarPrefixError) Error() string {
	return fmt.Sprintf("Planar %s: %v", e.phase, e.err)
}

func (e *particlePlanarPrefixError) Unwrap() error { return e.err }

func planarPrefix(phase string, err error) error {
	return &particlePlanarPrefixError{phase: phase, err: err}
}

func planarCheck32(phase string, values ...float32) error {
	if !planarFinite(values...) {
		return planarPrefix(phase, errors.New("reached operand exceeds the finite reuse domain"))
	}
	return nil
}

func (s *planarColliderState) updateWorld(constructorOrigin [3]float32, object *lsystem.DefinitionTransform, system lsystem.DefinitionTransform) error {
	var reachedObject func() (lsystem.DefinitionTransform, error)
	if object != nil {
		reachedObject = func() (lsystem.DefinitionTransform, error) { return *object, nil }
	}
	return s.updateWorldReached(constructorOrigin, reachedObject, func() (lsystem.DefinitionTransform, error) { return system, nil })
}

func (s *planarColliderState) updateWorldReached(constructorOrigin [3]float32, object, system func() (lsystem.DefinitionTransform, error)) error {
	initial := s.plane == [4]float32{constructorOrigin[0], constructorOrigin[1], constructorOrigin[2], 0}
	readSystem := func() (lsystem.DefinitionTransform, error) {
		if system == nil {
			return lsystem.DefinitionTransform{}, errors.New("Planar World requires its reached Manager.Target")
		}
		return system()
	}
	if !initial {
		if object == nil {
			return nil
		}
		objectWorld, err := object()
		if err != nil {
			return planarPrefix("collider initial object", err)
		}
		if objectWorld == s.previousObject {
			systemWorld, err := readSystem()
			if err != nil {
				return planarPrefix("collider initial system", err)
			}
			if systemWorld == s.previousSystem {
				return nil
			}
		}
	}
	s.origin = constructorOrigin
	s.rotation = [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	x, y := meshVector(s.parameters.XAxis), meshVector(s.parameters.YAxis)
	operands := [3][4]float32{{y[2], x[1], x[2], y[1]}, {x[2], y[0], x[0], y[2]}, {x[0], y[1], x[1], y[0]}}
	phases := [3][4]string{{"collider cross x yz", "collider cross x xy", "collider cross x xz", "collider cross x yy"}, {"collider cross y xz", "collider cross y yx", "collider cross y xx", "collider cross y yz"}, {"collider cross z xx", "collider cross z yy", "collider cross z xy", "collider cross z yx"}}
	var normal [3]float32
	for i, lane := range operands {
		if err := planarCheck32(phases[i][0], lane[0]); err != nil {
			return err
		}
		if err := planarCheck32(phases[i][1], lane[1]); err != nil {
			return err
		}
		left := pc24.Mul(float64(lane[0]), float64(lane[1]))
		if err := planarCheck32(phases[i][2], lane[2]); err != nil {
			return err
		}
		if err := planarCheck32(phases[i][3], lane[3]); err != nil {
			return err
		}
		right := pc24.Mul(float64(lane[2]), float64(lane[3]))
		normal[i] = float32(pc24.Sub(left, right))
	}
	if err := planarCheck32("collider normal", normal[:]...); err != nil {
		return err
	}
	normal = meshNormalizeExact(normal)
	if err := planarCheck32("collider width", s.parameters.Width); err != nil {
		return err
	}
	width, height := float64(s.parameters.Width), s.parameters.Height
	if object != nil {

		objectWorld, err := object()
		if err != nil {
			return planarPrefix("collider object", err)
		}
		systemWorld, err := readSystem()
		if err != nil {
			return planarPrefix("collider system", err)
		}
		magnitude := math.Float32bits(systemWorld.Scale) & 0x7fffffff
		if magnitude > 0 && magnitude <= 0x00200000 {
			return planarPrefix("collider inverse", errors.New("Inverse reciprocal/FST32 exceeds its finite reuse domain"))
		}
		inverse, err := lsystem.InverseInstanceTransform(systemWorld, lsystem.DefinitionPrecision24)
		if err != nil {
			return planarPrefix("collider inverse", err)
		}
		relative, err := lsystem.ComposeInstanceTransform(inverse, objectWorld, lsystem.DefinitionPrecision24)
		if err != nil {
			return planarPrefix("collider compose", err)
		}
		s.origin, s.rotation = relative.Translation, relative.Rotation
		if err := planarCheck32("collider rotation", relative.Rotation[:]...); err != nil {
			return err
		}
		if err := planarCheck32("collider rotation", normal[:]...); err != nil {
			return err
		}
		normal = lsystem.RotateInstanceVector(relative.Rotation, normal, lsystem.DefinitionPrecision24)
		if err := planarCheck32("collider rotated normal", normal[:]...); err != nil {
			return err
		}
		normal = meshNormalizeExact(normal)
		if err := planarCheck32("collider scale", relative.Scale); err != nil {
			return err
		}
		width = pc24.Mul(float64(relative.Scale), width)
		s.previousObject = objectWorld
		if err := planarCheck32("collider height", height); err != nil {
			return err
		}
		height = float32(pc24.Mul(float64(relative.Scale), float64(height)))
		s.previousSystem = systemWorld
	}
	halfWidth := pc24.Mul(width, .5)
	if err := planarCheck32("collider half height", height); err != nil {
		return err
	}
	halfHeight := pc24.Mul(float64(height), .5)
	s.extent = [2]float32{float32(pc24.Mul(halfWidth, halfWidth)), float32(pc24.Mul(halfHeight, halfHeight))}
	if err := planarCheck32("collider offset", normal[:]...); err != nil {
		return err
	}
	if err := planarCheck32("collider offset", s.origin[:]...); err != nil {
		return err
	}
	s.plane = [4]float32{normal[0], normal[1], normal[2], float32(planarDot(normal, s.origin))}
	if !planarFinite(s.plane[:]...) || !planarFinite(s.extent[:]...) {
		return planarPrefix("collider publish", errors.New("published World cache exceeds its finite reuse postcondition"))
	}
	return nil
}

func (s *planarColliderState) inside(point [3]float32, crossing bool) (bool, error) {
	type schedule struct {
		point, origin    [3]string
		rotate           [2]string
		xDot, yDot       [6]string
		xExtent, yExtent string
		ySquare          [3]string
	}
	p := schedule{
		point: [3]string{"contact point x", "contact point y", "contact point z"}, origin: [3]string{"contact origin x", "contact origin y", "contact origin z"},
		rotate:  [2]string{"contact rotate x", "contact rotate y"},
		xDot:    [6]string{"contact x axis z", "contact x offset z", "contact x axis y", "contact x offset y", "contact x offset x", "contact x axis x"},
		yDot:    [6]string{"contact y axis z", "contact y offset z", "contact y axis y", "contact y offset y", "contact y axis x", "contact y offset x"},
		xExtent: "contact width", yExtent: "contact height", ySquare: [3]string{"contact square z", "contact square y", "contact square x"},
	}
	if crossing {
		p = schedule{
			point: [3]string{"crossing point x", "crossing point y", "crossing point z"}, origin: [3]string{"crossing origin x", "crossing origin y", "crossing origin z"},
			rotate:  [2]string{"crossing rotate x", "crossing rotate y"},
			xDot:    [6]string{"crossing x axis z", "crossing x offset z", "crossing x axis y", "crossing x offset y", "crossing x offset x", "crossing x axis x"},
			yDot:    [6]string{"crossing y axis z", "crossing y offset z", "crossing y axis y", "crossing y offset y", "crossing y axis x", "crossing y offset x"},
			xExtent: "crossing width", yExtent: "crossing height", ySquare: [3]string{"crossing square z", "crossing square y", "crossing square x"},
		}
	}
	var relative [3]float32
	for i := range relative {
		if err := planarCheck32(p.point[i], point[i]); err != nil {
			return false, err
		}
		if err := planarCheck32(p.origin[i], s.origin[i]); err != nil {
			return false, err
		}
		relative[i] = float32(pc24.Sub(float64(point[i]), float64(s.origin[i])))
	}
	axisX, axisY := meshVector(s.parameters.XAxis), meshVector(s.parameters.YAxis)
	if err := planarCheck32(p.rotate[0], s.rotation[:]...); err != nil {
		return false, err
	}
	if err := planarCheck32(p.rotate[0], axisX[:]...); err != nil {
		return false, err
	}
	x := lsystem.RotateInstanceVector(s.rotation, axisX, lsystem.DefinitionPrecision24)
	if err := planarCheck32(p.rotate[1], s.rotation[:]...); err != nil {
		return false, err
	}
	if err := planarCheck32(p.rotate[1], axisY[:]...); err != nil {
		return false, err
	}
	y := lsystem.RotateInstanceVector(s.rotation, axisY, lsystem.DefinitionPrecision24)

	for i, value := range [6]float32{x[2], relative[2], x[1], relative[1], relative[0], x[0]} {
		if err := planarCheck32(p.xDot[i], value); err != nil {
			return false, err
		}
	}
	xDot := planarDot(x, relative)
	var px [3]float64
	for i := range px {
		px[i] = pc24.Mul(float64(x[i]), xDot)
	}
	for i, value := range [6]float32{y[2], relative[2], y[1], relative[1], y[0], relative[0]} {
		if err := planarCheck32(p.yDot[i], value); err != nil {
			return false, err
		}
	}
	yDot := planarDot(y, relative)
	var py [3]float32
	for i := range py {
		py[i] = float32(pc24.Mul(float64(y[i]), yDot))
	}
	xSquare := pc24.Add(pc24.Add(pc24.Mul(px[2], px[2]), pc24.Mul(px[1], px[1])), pc24.Mul(px[0], px[0]))
	if err := planarCheck32(p.xExtent, s.extent[0]); err != nil {
		return false, err
	}
	if !(xSquare < float64(s.extent[0])) {
		return false, nil
	}

	for i, lane := range [3]int{2, 1, 0} {
		if err := planarCheck32(p.ySquare[i], py[lane]); err != nil {
			return false, err
		}
	}
	ySquare := pc24.Add(pc24.Add(pc24.Mul(float64(py[2]), float64(py[2])), pc24.Mul(float64(py[1]), float64(py[1]))), pc24.Mul(float64(py[0]), float64(py[0])))
	if err := planarCheck32(p.yExtent, s.extent[1]); err != nil {
		return false, err
	}
	return ySquare < float64(s.extent[1]), nil
}

func (s *planarColliderState) query(previous float32, candidate *float32, position, velocity [3]float32, globals *planarColliderGlobals, next func() (*planarColliderState, error)) (*planarColliderState, error) {

	x, y := meshVector(s.parameters.XAxis), meshVector(s.parameters.YAxis)
	if candidate == nil || !planarFinite(previous, *candidate) || !planarFinite(position[:]...) || !planarFinite(s.plane[:]...) ||
		!planarFinite(s.extent[:]...) || !planarFinite(s.origin[:]...) || !planarFinite(s.rotation[:]...) || !planarFinite(x[:]...) || !planarFinite(y[:]...) {
		return nil, errors.New("PlanarCollider query exceeds its qualified finite input domain")
	}
	return s.queryReached(previous, candidate, position, func() ([3]float32, error) { return velocity, nil }, globals, next)
}

func (s *planarColliderState) queryReached(previous float32, candidate *float32, position [3]float32, readVelocity func() ([3]float32, error), globals *planarColliderGlobals, next func() (*planarColliderState, error)) (*planarColliderState, error) {
	normal := [3]float32{s.plane[0], s.plane[1], s.plane[2]}
	for i, value := range [7]float32{normal[2], position[2], normal[1], position[1], normal[0], position[0], s.plane[3]} {
		phases := [7]string{"distance normal z", "distance position z", "distance normal y", "distance position y", "distance normal x", "distance position x", "distance plane"}
		if err := planarCheck32(phases[i], value); err != nil {
			return nil, err
		}
	}
	threshold := float64(math.Float32frombits(0x3a83126f))
	wideDistance := pc24.Sub(planarDot(normal, position), float64(s.plane[3]))
	distance := float32(wideDistance)
	near := false
	if wideDistance < threshold {
		if err := planarCheck32("distance evaluate", distance); err != nil {
			return nil, err
		}
		near = -float64(distance) < threshold
	}
	if near {
		inside, err := s.inside(position, false)
		if err != nil {
			return nil, err
		}
		if inside {
			if err := planarCheck32("distance previous time", previous); err != nil {
				return nil, err
			}
			if candidate == nil {
				return nil, planarPrefix("distance candidate time", errors.New("candidate store lacks its reached pointer"))
			}
			*candidate = previous
			s.contactTime, s.contact = previous, position
			return s, nil
		}
	} else {
		if candidate == nil {
			return nil, planarPrefix("distance compare time", errors.New("candidate read lacks its reached pointer"))
		}
		if err := planarCheck32("distance compare time", *candidate); err != nil {
			return nil, err
		}
		if err := planarCheck32("distance compare previous", previous); err != nil {
			return nil, err
		}
		delta := pc24.Sub(float64(*candidate), float64(previous))
		if readVelocity == nil {
			return nil, planarPrefix("distance velocity", errors.New("query requires reached Description velocity"))
		}
		velocity, err := readVelocity()
		if err != nil {
			return nil, planarPrefix("distance velocity", err)
		}
		var travel [3]float64
		for i, phase := range [3]string{"distance velocity", "distance velocity y", "distance velocity z"} {
			if err := planarCheck32(phase, velocity[i]); err != nil {
				return nil, err
			}
			travel[i] = pc24.Mul(delta, float64(velocity[i]))
		}
		if err := planarCheck32("distance check normal z", normal[2]); err != nil {
			return nil, err
		}
		z := pc24.Mul(travel[2], float64(normal[2]))
		if err := planarCheck32("distance check normal y", normal[1]); err != nil {
			return nil, err
		}
		y := pc24.Mul(travel[1], float64(normal[1]))
		zy := pc24.Add(z, y)
		if err := planarCheck32("distance check normal x", normal[0]); err != nil {
			return nil, err
		}
		dot := pc24.Add(zy, pc24.Mul(travel[0], float64(normal[0])))
		if err := planarCheck32("distance check distance", distance); err != nil {
			return nil, err
		}
		endDistance := pc24.Add(float64(distance), dot)
		if math.Abs(endDistance) < threshold {
			endDistance = 0
		}
		if pc24.Mul(float64(distance), endDistance) < 0 {
			if globals == nil {
				return nil, planarPrefix("distance correction", errors.New("intersection requires its retained process state"))
			}
			initializeCorrection := globals.flags&1 == 0
			offset := float32(-pc24.Mul(pc24.Div(delta, dot), float64(distance)))
			if err := planarCheck32("distance read offset", offset); err != nil {
				return nil, err
			}
			var products [3]float64
			for i, phase := range [3]string{"distance scale x", "distance scale y", "distance scale z"} {
				if err := planarCheck32(phase, velocity[i]); err != nil {
					return nil, err
				}
				products[i] = pc24.Mul(float64(offset), float64(velocity[i]))
			}
			zProduct := float32(products[2])
			var point [3]float32
			point[0] = float32(pc24.Add(products[0], float64(position[0])))
			point[1] = float32(pc24.Add(products[1], float64(position[1])))
			if err := planarCheck32("distance product z", zProduct); err != nil {
				return nil, err
			}
			point[2] = float32(pc24.Add(float64(zProduct), float64(position[2])))
			if initializeCorrection {
				globals.correction()
			}
			for i, value := range [7]float32{point[2], normal[2], point[1], normal[1], point[0], normal[0], s.plane[3]} {
				phases := [7]string{"distance hit z", "distance hit normal z", "distance hit y", "distance hit normal y", "distance hit x", "distance hit normal x", "distance hit plane"}
				if err := planarCheck32(phases[i], value); err != nil {
					return nil, err
				}
			}
			errorDistance := pc24.Sub(planarDot(point, normal), float64(s.plane[3]))
			if pc24.Mul(errorDistance, float64(distance)) < 0 {
				magnitude := math.Abs(float64(point[0]))
				for i := 1; i < 3; i++ {
					if v := math.Abs(float64(point[i])); v > magnitude {
						magnitude = v
					}
				}
				if err := planarCheck32("distance tolerance", globals.tolerance); err != nil {
					return nil, err
				}
				factor := pc24.Mul(magnitude, float64(globals.tolerance))
				correctionX := pc24.Mul(factor, float64(normal[0]))
				correctionY := float32(pc24.Mul(factor, float64(normal[1])))
				correctionZ := float32(pc24.Mul(factor, float64(normal[2])))
				if distance < 0 {
					point[0] = float32(pc24.Sub(float64(point[0]), correctionX))
					if err := planarCheck32("distance correction y", correctionY); err != nil {
						return nil, err
					}
					point[1] = float32(pc24.Sub(float64(point[1]), float64(correctionY)))
					if err := planarCheck32("distance correction z", correctionZ); err != nil {
						return nil, err
					}
					point[2] = float32(pc24.Sub(float64(point[2]), float64(correctionZ)))
				} else {
					point[0] = float32(pc24.Add(correctionX, float64(point[0])))
					if err := planarCheck32("distance apply y", correctionY); err != nil {
						return nil, err
					}
					point[1] = float32(pc24.Add(float64(correctionY), float64(point[1])))
					if err := planarCheck32("distance apply z", correctionZ); err != nil {
						return nil, err
					}
					point[2] = float32(pc24.Add(float64(correctionZ), float64(point[2])))
				}
			}
			inside, err := s.inside(point, true)
			if err != nil {
				return nil, err
			}
			if inside {
				if err := planarCheck32("distance corrected offset", offset); err != nil {
					return nil, err
				}
				if err := planarCheck32("distance corrected time", previous); err != nil {
					return nil, err
				}
				contactTime := pc24.Add(float64(offset), float64(previous))
				*candidate = float32(contactTime)
				s.contact[0] = point[0]
				s.contactTime = float32(contactTime)
				s.contact[1], s.contact[2] = point[1], point[2]
				if next != nil {
					if found, err := next(); found != nil || err != nil {
						return found, err
					}
				}
				return s, nil
			}
		}
	}
	if next != nil {
		return next()
	}
	return nil, nil
}

type planarApplyProgress struct{ velocityMask uint8 }

func (s *planarColliderState) applyVelocityReached(now float32, velocity *[3]float32, progress *planarApplyProgress) error {
	normal := [3]float32{s.plane[0], s.plane[1], s.plane[2]}
	if err := planarCheck32("reflection normal y", normal[1]); err != nil {
		return err
	}
	if velocity == nil {
		return planarPrefix("reflection velocity y", errors.New("result lacks reached Description velocity"))
	}
	if err := planarCheck32("reflection velocity y", velocity[1]); err != nil {
		return err
	}
	y := pc24.Mul(float64(normal[1]), float64(velocity[1]))
	if err := planarCheck32("reflection normal z", normal[2]); err != nil {
		return err
	}
	if err := planarCheck32("reflection velocity z", velocity[2]); err != nil {
		return err
	}
	z := pc24.Mul(float64(normal[2]), float64(velocity[2]))
	yz := pc24.Add(y, z)
	if err := planarCheck32("reflection velocity x", velocity[0]); err != nil {
		return err
	}
	if err := planarCheck32("reflection normal x", normal[0]); err != nil {
		return err
	}
	dot := pc24.Add(yz, pc24.Mul(float64(velocity[0]), float64(normal[0])))
	var projection [3]float32
	for i := range projection {
		projection[i] = float32(pc24.Mul(dot, float64(normal[i])))
	}
	if err := planarCheck32("reflection time", now); err != nil {
		return err
	}
	if err := planarCheck32("reflection contact time", s.contactTime); err != nil {
		return err
	}
	if s.contactTime == now && dot < float64(math.Float32frombits(0x3a83126f)) {
		loads := [3]string{"reflection load x", "reflection load y", "reflection load z"}
		consumers := [3]string{"reflection project x", "reflection project y", "reflection project z"}
		for i := range velocity {
			if err := planarCheck32(loads[i], velocity[i]); err != nil {
				return err
			}
			if err := planarCheck32(consumers[i], projection[i]); err != nil {
				return err
			}
			velocity[i] = float32(pc24.Sub(float64(velocity[i]), float64(projection[i])))
			progress.velocityMask |= 1 << uint(i)
		}
		return nil
	}
	if err := planarCheck32("reflection projection x", projection[0]); err != nil {
		return err
	}
	twiceX := pc24.Add(float64(projection[0]), float64(projection[0]))
	if err := planarCheck32("reflection projection y", projection[1]); err != nil {
		return err
	}
	twiceY := pc24.Add(float64(projection[1]), float64(projection[1]))
	if err := planarCheck32("reflection projection z", projection[2]); err != nil {
		return err
	}
	twiceZ := float32(pc24.Add(float64(projection[2]), float64(projection[2])))
	if err := planarCheck32("reflection original x", velocity[0]); err != nil {
		return err
	}
	reflectedX := float32(pc24.Sub(float64(velocity[0]), twiceX))
	velocity[0] = reflectedX
	progress.velocityMask |= 1
	if err := planarCheck32("reflection original y", velocity[1]); err != nil {
		return err
	}
	reflectedY := pc24.Sub(float64(velocity[1]), twiceY)
	velocity[1] = float32(reflectedY)
	progress.velocityMask |= 2
	if err := planarCheck32("reflection original z", velocity[2]); err != nil {
		return err
	}
	if err := planarCheck32("reflection double z", twiceZ); err != nil {
		return err
	}
	reflectedZ := pc24.Sub(float64(velocity[2]), float64(twiceZ))
	velocity[2] = float32(reflectedZ)
	progress.velocityMask |= 4

	if err := planarCheck32("reflection bounce", s.parameters.Bounce); err != nil {
		return err
	}
	if err := planarCheck32("reflection result x", reflectedX); err != nil {
		return err
	}
	bounce := float64(s.parameters.Bounce)
	velocity[0] = float32(pc24.Mul(bounce, float64(reflectedX)))
	velocity[1] = float32(pc24.Mul(bounce, reflectedY))
	velocity[2] = float32(pc24.Mul(bounce, reflectedZ))
	return nil
}

func (s *planarColliderState) apply(now float32, position, velocity *[3]float32, spawn, remove func() error) error {
	if position == nil || velocity == nil || !planarFinite(velocity[:]...) || !planarFinite(s.plane[:3]...) || !planarFinite(s.contact[:]...) || !planarFinite(now, s.contactTime, s.parameters.Bounce) {
		return errors.New("PlanarCollider result exceeds its qualified finite input domain")
	}
	var progress planarApplyProgress
	if err := s.applyVelocityReached(now, velocity, &progress); err != nil {
		return err
	}
	*position = s.contact
	if s.parameters.SpawnOnCollide != 0 && spawn != nil {
		if err := spawn(); err != nil {
			return err
		}
	}
	if s.parameters.DieOnCollide != 0 {
		if remove == nil {
			return errors.New("PlanarCollider result requires its physical Data remove operator")
		}
		return remove()
	}
	return nil
}
