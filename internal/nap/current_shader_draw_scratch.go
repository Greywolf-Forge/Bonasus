// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"sync"
)

var drawScratchPool = sync.Pool{New: func() any { return new(CurrentShaderDrawScratch) }}

func BorrowShaderDrawScratch() *CurrentShaderDrawScratch {
	return drawScratchPool.Get().(*CurrentShaderDrawScratch)
}

func ReturnShaderDrawScratch(b *CurrentShaderDrawScratch) {
	b.Release()
	drawScratchPool.Put(b)
}

type CurrentShaderDrawScratch struct {
	pose               *Pose
	records            []NIFRecordRange
	locals             []NIFTransformRaw
	graph              []sceneObject
	order              []int
	shapes, poseShapes []RestShape
	world, correction  []affine
	hidden, corrected  []bool
	drawPath           []bool
}

func (b *CurrentShaderDrawScratch) Bind(tree *CurrentTree, view CurrentView) (*Pose, error) {
	return b.bind(tree, view, -1)
}

func (b *CurrentShaderDrawScratch) BindCull(tree *CurrentTree, view CurrentView, projection CurrentCullProjection) (*Pose, error) {
	if b == nil {
		return nil, errors.New("executed draw binding requires its owned scratch")
	}
	b.reset()
	if err := projection.validateView(tree, view); err != nil {
		return nil, err
	}
	return b.bind(tree, view, -1, projection)
}

func (b *CurrentShaderDrawScratch) BindObject(tree *CurrentTree, view CurrentView, object int) (*Pose, error) {
	if object < 0 {
		b.Release()
		return nil, errors.New("raw draw binding requires a reached object")
	}
	return b.bind(tree, view, object)
}

func (b *CurrentShaderDrawScratch) bind(tree *CurrentTree, view CurrentView, drawObject int, projections ...CurrentCullProjection) (*Pose, error) {
	if b == nil {
		return nil, errors.New("raw draw binding requires its owned scratch")
	}
	b.reset()
	if tree == nil {
		return nil, errors.New("raw draw binding requires its CURRENT publication")
	}
	if drawObject != -1 {
		var err error
		view, err = tree.shaderDrawObjectView(view, drawObject, projections...)
		if err != nil {
			return nil, err
		}
	}
	pose, err := tree.instanceDraw(view, nil, true, drawObject, b, projections...)
	if err != nil {
		b.reset()
		return nil, err
	}
	b.pose = pose
	return pose, nil
}

func (b *CurrentShaderDrawScratch) reset() {
	if b.pose == nil && len(b.order) == 0 && len(b.shapes) == 0 {
		return
	}
	if b.pose != nil {
		*b.pose = Pose{}
		b.pose = nil
	}
	clear(b.records[:cap(b.records)])
	clear(b.locals[:cap(b.locals)])
	clear(b.graph[:cap(b.graph)])
	clear(b.order[:cap(b.order)])
	clear(b.shapes[:cap(b.shapes)])
	clear(b.poseShapes)
	b.poseShapes = b.poseShapes[:0]
	clear(b.world[:cap(b.world)])
	clear(b.hidden[:cap(b.hidden)])
	clear(b.correction[:cap(b.correction)])
	clear(b.corrected[:cap(b.corrected)])
	clear(b.drawPath[:cap(b.drawPath)])
	b.order = b.order[:0]
	b.shapes = b.shapes[:0]
}

func (b *CurrentShaderDrawScratch) prepare(objects int) {
	b.records = rawDrawResize(b.records, objects)
	b.locals = rawDrawResize(b.locals, objects)
	b.graph = rawDrawResize(b.graph, objects)
	b.world = rawDrawResize(b.world, objects)
	b.hidden = rawDrawResize(b.hidden, objects)
	b.correction = rawDrawResize(b.correction, objects)
	b.corrected = rawDrawResize(b.corrected, objects)
	if cap(b.order) < objects {
		b.order = make([]int, 0, objects)
	}
}

func rawDrawResize[T any](buffer []T, count int) []T {
	if cap(buffer) < count {
		return make([]T, count)
	}
	return buffer[:count]
}

func (b *CurrentShaderDrawScratch) Release() {
	if b != nil {
		b.reset()
	}
}

func (b *CurrentShaderDrawScratch) Clear() {
	if b == nil {
		return
	}
	b.reset()
	b.records, b.locals, b.graph, b.order, b.shapes = nil, nil, nil, nil, nil
	b.poseShapes = nil
	b.world, b.hidden, b.correction, b.corrected = nil, nil, nil, nil
	b.drawPath = nil
}
