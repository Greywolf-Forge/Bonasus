//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

var _ presentation.PrivateSceneImagePoolProvider = (*GeometryResidency)(nil)

func (p *GeometryResidency) PrivateSceneImagePool(process *nap.EffectIssuer) (*presentation.PrivateSceneImagePool, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if process == nil || (p.w.rendererIssuer != nil && p.w.rendererIssuer != process) {
		return nil, errors.New("private image pool requires this Window's actual process")
	}
	if p.privateSceneImagePool == nil {
		pool, err := presentation.NewPrivateSceneImagePool(process, p)
		if err != nil {
			return nil, err
		}
		p.privateSceneImagePool = pool
	}
	if err := p.privateSceneImagePool.CheckProcess(process); err != nil {
		return nil, err
	}
	return p.privateSceneImagePool, nil
}
