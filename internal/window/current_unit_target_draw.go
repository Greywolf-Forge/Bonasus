//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type currentUnitTargetDraw struct {
	figure   *currentUnitFigure
	target   *spatialImageTarget
	borrow   spatialTargetBorrow
	parts    []spatialPart
	geometry []currentUnitGeometry
	retiring bool
}

func (f *currentUnitFigure) targetDraw(target *spatialImageTarget) (*currentUnitTargetDraw, error) {
	if f == nil || target == nil || !target.ready || target.owner == nil || target.failure != nil {
		return nil, errors.New("Unit target execution has no live figure/target owner")
	}
	if draw := f.targets[target]; draw != nil {
		if draw.retiring || draw.figure != f || draw.target != target || draw.borrow != target.borrow {
			return nil, errors.New("Unit target execution is retiring or rebound")
		}
		return draw, nil
	}
	draw := &currentUnitTargetDraw{figure: f, target: target, borrow: target.borrow}
	if f.targets == nil {
		f.targets = make(map[*spatialImageTarget]*currentUnitTargetDraw)
	}
	if target.draws == nil {
		target.draws = make(map[*currentUnitFigure]*currentUnitTargetDraw)
	}
	f.targets[target], target.draws[f] = draw, draw
	return draw, nil
}

func (draw *currentUnitTargetDraw) release() error {
	if draw == nil || draw.target == nil {
		return nil
	}
	w := draw.target.owner
	if err := w.check(); err != nil {
		return err
	}
	draw.retiring = true
	if err := draw.trim(0); err != nil {
		return err
	}
	delete(draw.target.draws, draw.figure)
	delete(draw.figure.targets, draw.target)
	draw.figure, draw.target = nil, nil
	return nil
}

func (draw *currentUnitTargetDraw) trim(keep int) error {
	if draw == nil || draw.target == nil || keep < 0 || keep > len(draw.parts) || len(draw.parts) != len(draw.geometry) {
		return errors.New("Unit target retirement lost its physical part range")
	}
	w := draw.target.owner
	if err := w.check(); err != nil {
		return err
	}
	for len(draw.parts) > keep {
		i := len(draw.parts) - 1
		completed := false
		err := w.withNativeCall(func() {
			w.releaseCurrentPart(&draw.parts[i])
			completed = true
		})
		if completed {
			draw.parts = draw.parts[:i]
			draw.geometry = draw.geometry[:i]
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (target *spatialImageTarget) hideDraws() error {
	if target == nil || target.owner == nil {
		return errors.New("Unit target has no Window")
	}
	if err := target.owner.check(); err != nil {
		return err
	}
	s := scene{w: target.owner}
	for _, draw := range target.draws {
		for i := range draw.parts {
			part := &draw.parts[i]
			if part.node != nil {
				s.set(part.node, "set_visible", false)
				part.visible = false
				if s.err != nil {
					return s.err
				}
			}
		}
	}
	return nil
}

func (target *spatialImageTarget) releaseDraws(w *Window) error {
	if target == nil || len(target.draws) == 0 {
		return nil
	}
	if target.owner != w {
		return errors.New("Unit target retirement reached another Window")
	}
	for _, draw := range target.draws {
		if err := draw.release(); err != nil {
			return err
		}
	}
	return nil
}

func (f *currentUnitFigure) releaseTargets() {
	if f == nil {
		return
	}
	for target, draw := range f.targets {
		if err := draw.release(); err != nil {
			target.failure = errors.Join(target.failure, err)
		}
	}
}

func (l *Land) closeWaterTargetDraws() error {
	if l == nil || l.fullWater == nil {
		return nil
	}

	if cold := l.fullWater.cold; cold != nil {
		l.fullWater.cold = nil
		if err := cold.release(); err != nil {
			return err
		}
	}

	for i := range l.fullWater.targets {
		if err := l.fullWater.targets[i].requireUnheld(); err != nil {
			return err
		}
	}
	for i := range l.fullWater.targets {
		if err := l.fullWater.targets[i].trimGround(l.window, 0); err != nil {
			return err
		}
		target := &l.fullWater.targets[i].scene
		target.ready = false
		if err := target.releaseDraws(l.window); err != nil {
			return err
		}
	}
	return nil
}

func (pass *currentUnitDrawPass) rigidPartContext(l *Land, plotSize float32, shift vec3) (*[]spatialPart, *[]currentUnitGeometry, currentDrawContext, error) {
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return nil, nil, currentDrawContext{}, err
	}
	if pass.target != nil {
		return parts, geometry, pass.context, nil
	}
	context := l.currentDrawContext(plotSize, shift)
	context.mapCaption = pass.figure.current.mapCaption
	return parts, geometry, context, nil
}

func (pass *currentUnitDrawPass) rigidStorage() (*[]spatialPart, *[]currentUnitGeometry, error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil {
		return nil, nil, errors.New("Unit packet lost its physical figure")
	}
	if draw := pass.target; draw != nil {
		if draw.retiring || draw.figure != pass.figure.current || draw.target == nil ||
			draw.borrow != pass.context.target || draw.target.borrow != draw.borrow || draw.target.failure != nil {
			return nil, nil, errors.New("Unit target cursor differs from the actual retained figure/target")
		}
		if err := pass.context.check(); err != nil {
			return nil, nil, err
		}
		return &draw.parts, &draw.geometry, nil
	}
	return &pass.figure.parts, &pass.figure.current.geometry, nil
}
