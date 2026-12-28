// SPDX-License-Identifier: MIT
package formation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type FlightCourse uint8

const (
	ExecuteFlight FlightCourse = iota
	DefendFlight
	EvadeFlight
)

type FlightInputs struct {
	Origin func() ([3]float32, error)
	Random func() (float32, error)
	Define func(string) (float32, error)
}
type Sortie [4][3]float32

func flightScale(v [3]float32, s float32) [3]float32 {
	for i := range v {
		v[i] = float32(pc24.Mul(float64(v[i]), float64(s)))
	}
	return v
}
func flightAdd(a, b [3]float32) [3]float32 {
	for i := range a {
		a[i] = float32(pc24.Add(float64(a[i]), float64(b[i])))
	}
	return a
}
func flightRight(v [3]float32) [3]float32 {
	side, _ := pc24.Normalize3([3]float32{v[1], -v[0], 0})
	return side
}
func (in FlightInputs) draw() (float32, error) {
	v, err := in.Random()
	if err != nil {
		return 0, err
	}
	if !finite(v) || v < 0 || v > 1 {
		return 0, errors.New("invalid SDK air mission random draw")
	}
	return v, nil
}
func (in FlightInputs) distance(name string) (float32, error) {
	v, err := in.Define(name)
	if err != nil {
		return 0, err
	}
	if !finite(v) || v < 0 {
		return 0, errors.New("invalid air mission distance " + name)
	}
	return v, nil
}

func NewSortie(course FlightCourse, target [3]float32, in FlightInputs) (Sortie, error) {
	var p Sortie
	if course > EvadeFlight || in.Origin == nil || in.Define == nil || in.Random == nil {
		return p, errors.New("incomplete air mission course")
	}
	origin, err := in.Origin()
	if err != nil {
		return p, err
	}
	forward := movementSubtract(target, origin)
	finish := "AIR_DEFEND_FINISH"
	if course != ExecuteFlight {
		forward[2] = 0
	}
	if course == EvadeFlight {

		side := flightScale(flightRight(forward), 200)
		p[0] = flightAdd(origin, side)
		forward, _ = pc24.Normalize3(forward)
		center, err := in.Origin()
		if err != nil {
			return p, err
		}
		p[1] = flightAdd(center, flightScale(forward, 100))
		p[2] = movementSubtract(p[0], side)
		forward = side
	} else {
		var length float32
		if course == ExecuteFlight {
			finish = "AIR_EXECUTE_FINISH"
			forward, _ = pc24.Normalize3(forward)
			reach, err := in.distance("AIR_EXECUTE_DISTANCE")
			if err != nil {
				return p, err
			}
			forward = flightScale(forward, reach)
			p[0] = movementSubtract(target, forward)

			length = float32(pc24.Length3([3]float32{forward[0], forward[2], forward[1]}))
		} else {
			p[0] = flightAdd(origin, flightScale(flightRight(forward), 100))
			length = float32(pc24.Length3(forward))
		}
		mid := flightScale(flightAdd(p[0], target), .5)
		draw, err := in.draw()
		if err != nil {
			return p, err
		}
		turn := float32(pc24.Mul(pc24.Sub(float64(draw), .5), 2))
		if turn < 0 {
			turn = min(turn, -.75)
		} else {
			turn = max(turn, .75)
		}
		offset := float32(pc24.Mul(pc24.Mul(float64(length), float64(float32(1.0/3))), float64(turn)))
		p[1] = flightAdd(mid, flightScale(flightRight(forward), offset))
		p[2] = target
	}
	draw, err := in.draw()
	if err != nil {
		return p, err
	}
	angle := float32(pc24.Mul(pc24.Sub(float64(draw), .5), float64(float32(.45*math.Pi))))
	s, c := pc24.SinCos(float64(angle))
	forward, _ = pc24.Normalize3(forward)
	x, y := float64(forward[0]), float64(forward[1])
	forward[0] = float32(pc24.Sub(pc24.Mul(x, float64(c)), pc24.Mul(y, float64(s))))
	forward[1] = float32(pc24.Add(pc24.Mul(x, float64(s)), pc24.Mul(y, float64(c))))
	end, err := in.distance(finish)
	if err != nil {
		return p, err
	}
	offset := flightScale(forward, end)
	if course == EvadeFlight {
		p[3] = movementSubtract(p[2], offset)
	} else {
		p[3] = flightAdd(p[2], offset)
	}
	for _, point := range p {
		for _, v := range point {
			if !finite(v) {
				return Sortie{}, errors.New("nonfinite air mission waypoint")
			}
		}
	}
	return p, nil
}

func (p Sortie) Movements(period [2]float32) ([3]Movement, error) {
	var legs [3]Movement
	var yaw [3]float32
	for i := range yaw {
		d := movementWrap(movementSubtract(p[i+1], p[i]), period)
		yaw[i] = pc24.Atan2Add(d[1], d[0], movementHalfPi)
	}
	for i := range legs {
		a := Figure{Point: p[i], Yaw: yaw[i]}
		b := Figure{Point: p[i+1], Yaw: yaw[min(i+1, len(yaw)-1)]}
		leg, err := NewSourceMovement(a, b, 1, period, true, 0)
		if err != nil {
			return legs, err
		}
		legs[i] = leg
	}
	return legs, nil
}
