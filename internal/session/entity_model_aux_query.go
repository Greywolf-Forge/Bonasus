//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

var entityModelQueryCandidates []*presentation.EntitySpatialEntry

func (h *services) queryEntityModelCuts(center [2]float32, radius float32, mask uint32, output *[]*lsystem.Circle) error {
	if h == nil {
		return errors.New("model-cut query lacks its current Engine")
	}
	return h.render.modelAux.queryCuts(center, radius, mask, output, h.currentEntitySpatial, GameMilliseconds)
}

func (a *entityModelAux) queryCuts(center [2]float32, radius float32, mask uint32, output *[]*lsystem.Circle, spatial func() (*presentation.EntitySpatialOwner, error), milliseconds func() uint32) error {
	if a == nil || a.stats == nil || milliseconds == nil {
		return errors.New("model-cut query lacks its physical A4/stats/clock")
	}
	stats := a.stats
	start := entityModelProfileMilliseconds(milliseconds())
	defer func() {
		end := entityModelProfileMilliseconds(milliseconds())
		elapsed := pc24.Sub(end, start)
		stats[0] = math.Float32bits(float32(pc24.Add(elapsed, float64(math.Float32frombits(stats[0])))))
		stats[1]++
	}()
	if !a.cutTrees {
		mask &^= 1
	}
	clear(entityModelQueryCandidates)
	entityModelQueryCandidates = entityModelQueryCandidates[:0]
	if spatial == nil {
		return errors.New("model-cut query lacks the current Engine spatial getter")
	}
	owner, err := spatial()
	if err != nil {
		return err
	}
	if err := owner.QueryAppend(center, radius, func(entry *presentation.EntitySpatialEntry) (bool, error) {
		model := entry.Model()
		if model == nil {
			return false, nil
		}
		common, ok := model.(entityAuxModel)
		if !ok {
			return false, &nap.UnsupportedCurrent{Operation: "model-cut query reached an unbound common+2C receiver"}
		}
		return common.entityModelCutRecords() != nil, nil
	}, &entityModelQueryCandidates); err != nil {
		return err
	}

	for index := 0; index < len(entityModelQueryCandidates); index++ {
		entry := entityModelQueryCandidates[index]
		if entry == nil {
			return errors.New("model-cut query lost a borrowed candidate")
		}
		model := entry.Model()
		if model == nil {
			return errors.New("model-cut query lost its borrowed physical model")
		}
		common, ok := model.(entityAuxModel)
		if !ok {
			return &nap.UnsupportedCurrent{Operation: "model-cut query reached an unbound fresh common+2C receiver"}
		}
		cuts := common.entityModelCutRecords()
		if cuts == nil {
			continue
		}
		for recordIndex := 0; ; recordIndex++ {
			record, present, err := cuts.BorrowCircleAt(recordIndex)
			if err != nil {
				return err
			}
			if !present {
				break
			}
			if int32(record.Kind&mask) <= 0 {
				continue
			}
			admitted, err := entityModelCutIntersects(center, radius, record)
			if err != nil {
				return err
			}
			if !admitted {
				continue
			}
			if output == nil {
				return errors.New("model-cut query reached an absent caller output")
			}
			*output = append(*output, record)
		}
	}
	return nil
}

func entityModelProfileMilliseconds(value uint32) float64 {
	result := float64(int32(value))
	if int32(value) < 0 {
		result = pc24.Add(result, 4294967296)
	}
	return result
}

func entityModelCutIntersects(center [2]float32, radius float32, record *lsystem.Circle) (bool, error) {
	finite := func(value float32) bool { return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0) }
	if !finite(center[0]) || !finite(record.Center[0]) {
		return false, errors.New("model-cut query X is outside finite source scope")
	}
	dx := float32(pc24.Sub(float64(center[0]), float64(record.Center[0])))
	if !finite(dx) {
		return false, errors.New("model-cut query X store overflow")
	}
	if !finite(center[1]) || !finite(record.Center[1]) {
		return false, errors.New("model-cut query Y is outside finite source scope")
	}
	dy := float32(pc24.Sub(float64(center[1]), float64(record.Center[1])))
	if !finite(dy) {
		return false, errors.New("model-cut query Y store overflow")
	}
	distance := pc24.Add(pc24.Mul(float64(dy), float64(dy)), pc24.Mul(float64(dx), float64(dx)))
	if !finite(record.Radius) || !finite(radius) {
		return false, errors.New("model-cut query radius is outside finite source scope")
	}
	radii := pc24.Add(pc24.Mul(float64(record.Radius), float64(record.Radius)), pc24.Mul(float64(radius), float64(radius)))
	return pc24.Sub(distance, radii) <= 0, nil
}
