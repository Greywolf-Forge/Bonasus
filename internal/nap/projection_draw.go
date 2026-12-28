// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (p *Pose) ProjectDraw(order []int, dst []RestShape) ([]RestShape, error) {
	if p != nil && p.current != nil && p.current.rawShaderDraw {
		return dst[:0], fmt.Errorf("raw shader draw view cannot enter CPU shape projection")
	}
	dst = dst[:0]
	if p == nil || p.current == nil {
		return dst, fmt.Errorf("ordered draw projection requires retained CURRENT")
	}
	if drawResultAliasesShapes(p.Shapes, dst) {
		return nil, fmt.Errorf("draw output overlaps Pose.Shapes")
	}
	if len(order) == 0 {
		return dst, nil
	}
	if err := p.applyGraph(nil); err != nil {
		return dst, err
	}
	for _, index := range order {
		if index < 0 || index >= len(p.Shapes) {
			return dst, fmt.Errorf("draw shape index %d outside view of %d shapes", index, len(p.Shapes))
		}
		if err := p.materializeShape(index); err != nil {
			return dst, err
		}
		dst = append(dst, p.Shapes[index])
	}
	return dst, nil
}

func drawResultAliasesShapes(shapes, dst []RestShape) bool {
	if len(shapes) == 0 || cap(dst) == 0 {
		return false
	}
	dst = dst[:cap(dst)]
	for i := range shapes {
		if &shapes[i] == &dst[0] {
			return true
		}
	}
	for i := range dst {
		if &dst[i] == &shapes[0] {
			return true
		}
	}
	return false
}
