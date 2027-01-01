// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"image"
	"math"
)

type FogTransition struct {
	view    *Visibility
	raster  *image.NRGBA
	current []float32
	moving  []fogChange
}

type fogChange struct {
	index   int
	target  float32
	settled byte
}

func (f *FogTransition) Target(view *Visibility, animate bool) (*image.NRGBA, error) {
	if view == nil {
		return nil, errors.New("fog target has no visibility")
	}
	if f.view.Same(view) && (animate || len(f.moving) == 0) {
		return f.raster, nil
	}
	if !f.view.SameCapture(view) {
		raster, err := view.newFogRaster()
		if err != nil {
			return nil, err
		}
		f.raster = raster
		f.current = make([]float32, view.width*view.height*16)
		animate = false
	}
	animate = animate && f.view.FogMode() == FogOfWarUnexplored && view.mode == FogOfWarUnexplored
	f.view = view
	f.moving = f.moving[:0]
	view.fogTargets(view.mode == FogOfWarOff, func(x, y int, level float64) {
		i := y*(4*view.width) + x
		target := float32(level)
		if animate && f.current[i] != target {
			f.moving = append(f.moving, fogChange{i, target, fogGray(level)})
			return
		}
		f.current[i] = target
		view.writeFogSample(f.raster, x, y, fogGray(level))
	})
	return f.raster, nil
}

func (f *FogTransition) Advance(delta float32) (*image.NRGBA, error) {
	if len(f.moving) == 0 || delta == 0 {
		return nil, nil
	}
	if delta < 0 || math.IsNaN(float64(delta)) || math.IsInf(float64(delta), 0) {
		return nil, errors.New("invalid fog frame delta")
	}
	step := min(delta, .2)
	width := 4 * f.view.width
	next := f.moving[:0]
	var changed *image.NRGBA
	for _, c := range f.moving {
		current := f.current[c.index]
		alpha := step * .5
		if c.target > current {
			alpha = step * 2
		}
		v := float32(current*(1-alpha)) + float32(c.target*alpha)
		gray := c.settled
		if math.Abs(float64(c.target-v)) < .01 {
			v = c.target
		} else {
			gray = fogGray(float64(v))
			next = append(next, c)
		}
		f.current[c.index] = v
		x, y := c.index%width, c.index/width
		if f.raster.Pix[y*f.raster.Stride+x*4] != gray {
			f.view.writeFogSample(f.raster, x, y, gray)
			changed = f.raster
		}
	}
	f.moving = next
	return changed, nil
}
