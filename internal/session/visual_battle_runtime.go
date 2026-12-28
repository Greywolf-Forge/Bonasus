//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (r visualBattleReceiver) figureQuery(f *visualBattleFigure) (unitSubQueries, error) {
	if f == nil {
		return unitSubQueries{}, errors.New("Battle reached a null physical descriptor")
	}
	sub, ok := f.sub.(visualBattleSubReceiver)
	if !ok {
		return unitSubQueries{}, errors.New("Battle descriptor lost its physical Sub receiver")
	}
	return sub.query()
}
func (r visualBattleReceiver) singleFigures() (bool, error) { return ClientOption(r.provider, true, 0) }
func (r visualBattleReceiver) figureKind(f *visualBattleFigure) (int32, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return 0, err
	}
	return q.sub.sourceKind, nil
}
func (r visualBattleReceiver) parentPoint(unit missionUnit) ([3]float32, error) {
	q, err := r.query(unit)
	if err != nil {
		return [3]float32{}, err
	}
	if q.body == nil || q.body.runtime == nil {
		return [3]float32{}, &nap.UnsupportedCurrent{Operation: "battle: parent has no spatial owner"}
	}
	local, err := q.body.runtime.tree.Local(q.body.runtime.parentRoot)
	return local.Translation, err
}
func (r visualBattleReceiver) predictedPoint(f *visualBattleFigure) ([3]float32, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return [3]float32{}, err
	}
	value, err := q.sub.predicted()
	return value.Point, err
}
func (r visualBattleReceiver) predictedYaw(f *visualBattleFigure) (float32, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return 0, err
	}
	value, err := q.sub.predicted()
	return value.Yaw, err
}
func (r visualBattleReceiver) maximumHP(f *visualBattleFigure) (int32, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return 0, err
	}
	return q.maximumHitPoints()
}
func (r visualBattleReceiver) canFight(f *visualBattleFigure) (bool, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return false, err
	}
	return q.canFight()
}
func (r visualBattleReceiver) random() (float32, error) {

	var draw [1]float32
	err := drawFigureFloats(r.provider, draw[:])
	return draw[0], err
}

func battlePlotDirection(from, to unitSubQueries) (int32, error) {
	y0, err := from.plotY()
	if err != nil {
		return 0, err
	}
	y1, err := to.plotY()
	if err != nil {
		return 0, err
	}
	wrapY, err := from.mapWrapY()
	if err != nil {
		return 0, err
	}
	height, err := from.mapHeight()
	if err != nil {
		return 0, err
	}
	dy := battleWrappedPlotDelta(y1-y0, height, wrapY)
	x0, err := from.plotX()
	if err != nil {
		return 0, err
	}
	x1, err := to.plotX()
	if err != nil {
		return 0, err
	}
	wrapX, err := from.mapWrapX()
	if err != nil {
		return 0, err
	}
	width, err := from.mapWidth()
	if err != nil {
		return 0, err
	}
	dx := battleWrappedPlotDelta(x1-x0, width, wrapX)
	abs := func(v int32) int32 {
		if v < 0 {
			return -v
		}
		return v
	}
	if abs(dx) > 1 || abs(dy) > 1 {
		return -1, nil
	}
	return from.xyDirection(dx+1, dy+1)
}
func battleWrappedPlotDelta(delta, size int32, wrap bool) int32 {
	if wrap {
		if delta > size/2 {
			return delta - size
		}
		if delta < -(size / 2) {
			return delta + size
		}
	}
	return delta
}
