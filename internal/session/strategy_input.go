//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) strategyPlayer(p gamecore.Provider) (int32, error) {
	q := signGraphQueries{host: h, provider: p, world: h.signs.world}
	owner, err := q.activePlayer()
	if err != nil {
		return 0, err
	}
	if owner < 0 || int(owner) >= len(h.score.stamps) {
		return 0, errors.New("strategy player outside SDK player domain")
	}
	return owner, nil
}

func (h *services) strokePoint(p gamecore.Provider, v GroundProjection, x, y int, begin bool) error {
	if v.Landscape == nil {
		return errors.New("strategy stroke requires the applied terrain")
	}
	size := v.Landscape.PlotSize()
	eye, dir, ok := v.GroundRay(float32(x), float32(y), size)
	if !ok {
		return nil
	}
	point, err := v.Landscape.InputPoint(eye, dir)
	if err != nil {
		return err
	}
	point[2] += 25
	var span [2]float32
	for k, n := range [2]int{v.Width, v.Height} {
		wrap, err := h.currentMapWrap(p, k)
		if err != nil {
			return err
		}
		width := float32(n) * size
		if width <= 0 {
			return errors.New("invalid strategy map span")
		}
		if wrap {
			span[k] = width
			if point[k] > width/2 {
				point[k] -= width
			} else if point[k] < -width/2 {
				point[k] += width
			}
		}
		if point[k] > width/2 || point[k] < -width/2 {
			return nil
		}
	}
	if begin {
		owner, err := h.strategyPlayer(p)
		if err != nil {
			return err
		}
		h.lines.begin(owner, len(h.score.stamps), point)
	} else {
		h.lines.move(point, span)
	}
	return nil
}

func (h *services) eraseStrategyAt(p gamecore.Provider, k GroundPointer) error {
	owner, err := h.strategyPlayer(p)
	if err != nil {
		return err
	}
	view := k.View
	if view.Landscape == nil {
		return errors.New("strategy delete requires the applied terrain")
	}
	if h.lines.eraseAt(owner, view, k.ClientX, k.ClientY) || len(h.signs.records) == 0 {
		return nil
	}
	if view.Perspective == nil {
		return errors.New("sign pick requires the applied camera")
	}
	images, err := h.currentEntitySpatialImages(p, *view.Perspective)
	if err != nil {
		return err
	}
	for _, sign := range h.signs.records {
		if sign.value.Owner != owner {
			continue
		}
		visible, e := sign.SpatialVisible()
		if e != nil {
			return e
		}
		if !visible {
			continue
		}
		model := &sign.physical.model
		root, e := model.borrowRoot()
		if e != nil {
			return e
		}
		for _, image := range images {
			eye, dir := image.Frame.PickRay(float64(k.ClientX), float64(k.ClientY))
			hit, e := model.tree.PickEntitySecondary(root, nap.CurrentEntityPickRay{Origin: eye, Direction: dir})
			if e != nil {
				return e
			}
			if hit {
				if e = RemoveMapSign(p, sign.value.X, sign.value.Y, owner); e != nil {
					return e
				}
				return h.finishInput(p)
			}
		}
	}
	return nil
}
