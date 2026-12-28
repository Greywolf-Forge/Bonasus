// SPDX-License-Identifier: MIT
package nap

import "math"

type currentAlphaSort struct {
	a               *currentAlphaAccumulator
	phase           uint8
	direction       [3]float32
	closest         bool
	node            *currentAlphaListNode
	index           int32
	geometry        CurrentAccumulatorGeometry
	newGeometry     *currentAlphaGeometryArray
	oldDepth        *currentAlphaDepthArray
	allocationCount uint32
	camera          CurrentCameraReference
	depthValue      float64
}

func (r CurrentAlphaAccumulatorReference) Sort() error {
	a, err := r.live()
	if err != nil {
		return err
	}
	return (&currentAlphaSort{a: a}).run()
}
func (f *currentAlphaSort) run() error {
	a := f.a
	for {
		switch f.phase {
		case 0:
			a.numItems = a.count
			if a.numItems == 0 {
				f.phase = 10
				continue
			}
			if int32(a.numItems) > int32(a.capacity) {
				f.phase = 1
			} else {
				f.phase = 6
			}
		case 1:
			if err := freeCurrentAlphaGeometry(a.geometry); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 2
		case 2:
			f.allocationCount = a.numItems
			a.capacity = f.allocationCount
			f.phase = 11
		case 11:
			array, err := newCurrentAlphaGeometry(f.allocationCount)
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			f.newGeometry = array
			f.phase = 3
		case 3:
			f.oldDepth = a.depths
			a.geometry = f.newGeometry
			f.phase = 12
		case 12:
			if err := freeCurrentAlphaDepth(f.oldDepth); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 4
		case 4:
			f.allocationCount = a.capacity
			f.phase = 13
		case 13:
			array, err := newCurrentAlphaDepth(f.allocationCount)
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			a.depths = array
			f.phase = 6
		case 6:
			f.camera = a.camera
			f.phase = 14
		case 14:
			world, err := f.camera.World()
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			f.direction = [3]float32{world.Rotation[0], world.Rotation[3], world.Rotation[6]}
			f.node = a.head
			f.closest = a.closestPoint != 0
			f.phase = 7
		case 7:
			if f.index >= int32(a.numItems) {
				f.phase = 9
				continue
			}
			if f.node == nil || a.geometry == nil || a.geometry.freed ||
				int(f.index) >= len(a.geometry.values) {
				return currentAlphaStopped(f, unsupportedCurrent("Alpha Sort reached unavailable list/geometry storage"))
			}
			entry := f.node.geometry
			f.node = f.node.next
			a.geometry.values[f.index] = entry
			f.geometry = a.geometry.values[f.index]
			f.phase = 8
		case 8:
			n, err := currentExplicitStateGeometry(f.geometry.reference)
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			b := n.bound
			value := currentX87Add(
				currentX87Add(currentX87Mul(float64(f.direction[1]), float64(b.Center[1])),
					currentX87Mul(float64(f.direction[2]), float64(b.Center[2]))),
				currentX87Mul(float64(f.direction[0]), float64(b.Center[0])))
			if f.closest {
				value = currentX87Sub(value, float64(b.Radius))
			}
			f.depthValue = value
			f.phase = 15
		case 15:
			if a.depths == nil || a.depths.freed || int(f.index) >= len(a.depths.values) {
				return currentAlphaStopped(f, unsupportedCurrent("Alpha Sort reached unavailable depth-array storage"))
			}
			a.depths.values[f.index] = float32(f.depthValue)
			f.index++
			f.phase = 7
		case 9:
			if err := a.partition(0, int32(a.numItems-1)); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 10
		case 10:
			return nil
		}
	}
}

func currentAlphaPivot(values []float32, left, right int32) float32 {
	middle := int32(uint32(left)+uint32(right)) >> 1
	l, m, r := values[left], values[middle], values[right]
	if l < m {
		if m < r {
			return m
		}
		if l < r {
			return r
		}
		return l
	}
	if l < r {
		return l
	}
	if m < r {
		return r
	}
	return m
}

func currentAlphaLoadStore32(value float32) float32 {
	bits := math.Float32bits(value)
	if bits&0x7f800000 == 0x7f800000 && bits&0x007fffff != 0 {
		bits |= 0x00400000
	}
	return math.Float32frombits(bits)
}
func (a *currentAlphaAccumulator) partition(left, right int32) error {
	for right > left {
		if left < 0 || right < 0 || a.geometry == nil || a.geometry.freed ||
			a.depths == nil || a.depths.freed ||
			int64(right) >= int64(len(a.geometry.values)) || int64(right) >= int64(len(a.depths.values)) {
			return unsupportedCurrent("Alpha partition reached unavailable signed range")
		}
		pivot := currentAlphaPivot(a.depths.values, left, right)
		i, j := left-1, right+1
		for {
			for {
				j--
				if !(pivot < a.depths.values[j]) {
					break
				}
			}
			for {
				i++
				if !(pivot > a.depths.values[i]) {
					break
				}
			}
			if i >= j {
				break
			}
			a.geometry.values[i], a.geometry.values[j] = a.geometry.values[j], a.geometry.values[i]
			leftDepth := currentAlphaLoadStore32(a.depths.values[i])
			a.depths.values[i] = a.depths.values[j]
			a.depths.values[j] = leftDepth
		}
		if j == right {
			right = j - 1
			continue
		}
		if err := a.partition(left, j); err != nil {
			return err
		}
		left = j + 1
	}
	return nil
}

type currentAlphaFinish struct {
	a           *currentAlphaAccumulator
	renderer    CurrentAccumulatorRenderer
	sort        *currentAlphaSort
	phase       uint8
	geometry    CurrentAccumulatorGeometry
	pendingDraw error
}

func (r CurrentAlphaAccumulatorReference) Finish(renderer CurrentAccumulatorRenderer) error {
	a, err := r.live()
	if err != nil {
		return err
	}
	if !renderer.known {
		return unsupportedCurrent("Alpha Finish lacks its captured renderer")
	}
	if renderer.draw == nil {
		return nil
	}
	return (&currentAlphaFinish{a: a, renderer: renderer, sort: &currentAlphaSort{a: a}}).run()
}
func (f *currentAlphaFinish) run() error {
	a := f.a
	for {
		switch f.phase {
		case 0:
			if err := f.sort.run(); err != nil {
				return currentAlphaStopped(f, err)
			}
			a.cursor = a.numItems
			a.cursorKnown = true
			f.phase = 1
		case 1:
			if _, err := (CurrentAlphaAccumulatorReference{value: a}).live(); err != nil {
				return currentAlphaStopped(f, err)
			}
			if a.cursor == 0 {
				f.phase = 4
				continue
			}
			a.cursor--
			f.phase = 2
		case 2:
			g, err := a.geometryAt(a.cursor)
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			f.geometry = g
			if g.reference.IsNull() {
				f.phase = 4
			} else {
				f.phase = 3
			}
		case 3:
			if err := currentAlphaDraw(f.renderer, f.geometry, &f.pendingDraw); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 1
		case 4:
			if err := a.drain(); err != nil {
				return currentAlphaStopped(f, err)
			}
			a.camera = CurrentCameraReference{}
			f.phase = 5
		case 5:
			return nil
		}
	}
}
