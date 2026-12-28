//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
)

func (s *scene) checkTablePaint(edges [][2]uint64) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	return s.checkEdges(edges)
}

func (s *scene) retireTablePaint(owner tableOwner, edges [][2]uint64) error {
	read := scene{w: s.w}
	ids := make([]uint64, 0, len(edges))
	for _, edge := range edges {
		ids = append(ids, edge[0])
		if read.objectByID(edge[0]) != nil {
			return errors.Join(read.err, fmt.Errorf("Table passive paint node %d survived removal", edge[0]))
		}
	}
	if read.err == nil && owner.forgetNodes != nil {
		owner.forgetNodes(ids)
	}
	return read.err
}
