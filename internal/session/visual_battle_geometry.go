// SPDX-License-Identifier: MIT
package session

import "bonasusx5/internal/pc24"

type battleMapQueries interface {
	mapWrapX() (bool, error)
	mapWrapY() (bool, error)
	mapWidth() (int32, error)
	mapHeight() (int32, error)
	plotSize() (float32, error)
}

func battleWrapDelta(q battleMapQueries, delta [3]float32) ([3]float32, error) {
	for axis := 0; axis < 2; axis++ {
		var wrap bool
		var err error
		if axis == 0 {
			wrap, err = q.mapWrapX()
		} else {
			wrap, err = q.mapWrapY()
		}
		if err != nil {
			return delta, err
		}
		if !wrap {
			continue
		}
		var count int32
		if axis == 0 {
			count, err = q.mapWidth()
		} else {
			count, err = q.mapHeight()
		}
		if err != nil {
			return delta, err
		}
		count32 := float32(count)
		size, err := q.plotSize()
		if err != nil {
			return delta, err
		}
		period := pc24.Mul(float64(size), float64(count32))
		twice := pc24.Add(float64(delta[axis]), float64(delta[axis]))
		if twice > period {
			delta[axis] = float32(pc24.Sub(float64(delta[axis]), period))
		} else if twice < -period {
			delta[axis] = float32(pc24.Add(float64(delta[axis]), period))
		}
	}
	return delta, nil
}
func battleDifference(to, from [3]float32) (out [3]float32) {
	for i := range out {
		out[i] = float32(pc24.Sub(float64(to[i]), float64(from[i])))
	}
	return
}
func battleCombatAction(action int32) bool { return action >= 0 && action < 8 }
func battleMeleeAction(action int32) bool {
	return action == 0 || action == 2 || action == 4 || action == 6
}

func battleExchangeAngle(self, other *visualBattleFigure, direction int32, directionAngle func(int32) (float32, error)) (float64, error) {
	otherAngle := other.angle
	selfAngle := self.angle
	facing, err := directionAngle(direction)
	if err != nil {
		return 0, err
	}
	return pc24.Sub(pc24.Sub(float64(facing), float64(otherAngle)), float64(selfAngle)), nil
}
