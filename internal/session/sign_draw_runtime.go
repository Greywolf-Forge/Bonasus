//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (r *mapSignRecord) drawPhysical(camera presentation.WorldFrame, cameras []presentation.WorldFrame, publish func(*nap.CurrentTree, int, int32, int32, bool, presentation.WorldFrame) error) error {
	if err := r.checkPhysical(); err != nil {
		return err
	}
	s, q := &r.physical, r.query
	calls := q.cameraCalls(cameras, func() *lsystem.DefinitionTransform { return s.fallback }, func(sameCamera presentation.WorldFrame) error {
		return s.draw(r.SpatialVisible, func(tree *nap.CurrentTree, root int, class, key int32, flag bool) error {
			if publish == nil {
				return &nap.UnsupportedCurrent{Operation: "Sign DRAW reached absent actual generated publication receiver"}
			}
			return publish(tree, root, class, key, flag, sameCamera)
		}, func() bool { return q.host.render.mask&0x10 != 0 })
	})
	return s.failed(updateSignCamera(&s.model, camera, calls))
}
