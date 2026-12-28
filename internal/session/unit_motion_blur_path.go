//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (sub *unitSubRuntime) motionBlurQueueDuration() (float32, error) {
	if _, err := sub.sourceQueue(); err != nil {
		return 0, err
	}
	var total float32
	for _, command := range sub.queue {
		duration, err := command.sourceDuration()
		if err != nil {
			return 0, err
		}
		total = unitSubAdd(duration, total)
	}
	if !unitSubFinite(total) {
		return 0, errors.New("Unit motion-blur queue duration overflow")
	}
	return total, nil
}

func (sub *unitSubRuntime) motionBlurPath(call unitSubCall) ([][3]float32, float32, error) {
	onGround := func(point [3]float32) ([3]float32, error) {
		terrain, err := sub.terrain(call)
		if err != nil {
			return [3]float32{}, err
		}
		water := terrain.WaterElevation()
		height, err := terrain.HeightAt(point, false)
		if err != nil {
			return [3]float32{}, err
		}
		if height < water {
			height = water
		}
		if !unitSubFinite(height) {
			return [3]float32{}, errors.New("Unit motion-blur terrain returned a nonfinite height")
		}
		point[2] = height
		return point, nil
	}
	points := make([][3]float32, 0, 30)
	var at float32
	var comparison float64
	for {
		duration, err := sub.motionBlurQueueDuration()
		if err != nil {
			return nil, 0, err
		}
		if !(comparison < float64(duration)) {
			break
		}
		point, err := sub.motionBlurQueueSample(at)
		if err != nil {
			return nil, 0, err
		}
		point, err = onGround(point)
		if err != nil {
			return nil, 0, err
		}
		if len(points) == 0 || motionBlurDistance(points[len(points)-1], point) > 10 {
			points = append(points, point)
		}
		next := pc24.Add(float64(at), float64(math.Float32frombits(0x3d4ccccd)))
		if !(next > comparison) {
			return nil, 0, errors.New("Unit motion-blur sample clock cannot advance in source precision")
		}
		at, comparison = float32(next), next
	}
	if len(points) < 2 {
		return nil, 0, nil
	}
	endpoint, err := sub.motionBlurQueueEndpoint()
	if err != nil {
		return nil, 0, err
	}
	endpoint, err = onGround(endpoint)
	if err != nil {
		return nil, 0, err
	}
	points = append(points, endpoint)
	var total float32
	for i := 1; i < len(points); i++ {
		total = float32(pc24.Add(motionBlurDistance(points[i], points[i-1]), float64(total)))
	}
	if !unitSubFinite(total) {
		return nil, 0, errors.New("Unit motion-blur path length overflow")
	}
	return points, total, nil
}
