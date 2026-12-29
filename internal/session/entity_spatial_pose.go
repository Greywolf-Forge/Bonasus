// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type entitySpatialPoseCalls[T any] interface {
	entitySpatialDrawCalls[T]
	flags(T) uint32
	poseTime(T, float32) error
	pose(T) error
	finishPose(T)
}

type entitySpatialFrameCalls[T any] interface {
	entitySpatialPoseCalls[T]
	refused(model T, operation string, cause error) error
}

type entitySpatialDrawCalls[T any] interface {
	priority(T) (int32, error)
	class(T) (int32, error)
	rootWorld(T) ([3]float32, error)
}

func appendEntitySpatialPose[T any](records []entitySpatialDrawRecord[T], model T, view int, eye [3]float32, delta float32, calls entitySpatialPoseCalls[T]) ([]entitySpatialDrawRecord[T], error) {
	flags := calls.flags(model)
	if flags&6 != 0 && flags&0x40 == 0 {
		if err := calls.poseTime(model, delta); err != nil {
			return records, err
		}
		if err := calls.pose(model); err != nil {
			return records, err
		}
		calls.finishPose(model)
	}
	return appendEntitySpatialDraw(records, model, view, eye, calls)
}

func appendEntitySpatialDraw[T any](records []entitySpatialDrawRecord[T], model T, view int, eye [3]float32, calls entitySpatialDrawCalls[T]) ([]entitySpatialDrawRecord[T], error) {
	priority, err := calls.priority(model)
	if err != nil {
		return records, err
	}
	class, err := calls.class(model)
	if err != nil {
		return records, err
	}

	world, err := calls.rootWorld(model)
	if err != nil {
		return records, err
	}
	distance, err := entitySpatialDistanceSquared(world, eye)
	if err != nil {
		return records, err
	}
	records = append(records, entitySpatialDrawRecord[T]{
		key: entitySpatialDrawKey(class, priority), view: view, model: model,
		distanceSquared: distance,
	})
	return records, nil
}

func entitySpatialDistanceSquared(world, eye [3]float32) (float32, error) {
	var delta [3]float64
	for axis := 0; axis < 3; axis++ {
		a, b := float64(world[axis]), float64(eye[axis])
		if math.IsNaN(a) || math.IsInf(a, 0) || math.IsNaN(b) || math.IsInf(b, 0) {
			return 0, errors.New("spatial draw position exceeds finite source admission")
		}
		delta[axis] = pc24.Sub(a, b)
	}
	z := pc24.Mul(delta[2], delta[2])
	y := pc24.Mul(delta[1], delta[1])
	zy := pc24.Add(z, y)
	x := pc24.Mul(delta[0], delta[0])
	return float32(pc24.Add(zy, x)), nil
}
