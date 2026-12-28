//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
)

func (c *cityLSystemRuntime) beginRegeneration(
	model func() (*entityModelMetadata, error), fields *plotGraphicsProcessFields,
) (rebuild bool, err error) {
	if c == nil {
		return false, errors.New("City regeneration lacks its physical LSystem")
	}
	if c.failure != nil {
		return false, c.failure
	}
	if !c.ready || c.terminalStarted || c.baseClearEntered || c.regenerationActive || c.groundCall != nil {
		return false, errors.New("City regeneration outside a completed live invocation")
	}
	c.regenerationActive = true
	defer func() {
		if err != nil {
			err = c.fail(err)
		}
	}()
	for _, clear := range []func(*entityModelMetadata){
		func(m *entityModelMetadata) { m.metadata.ClearCutTrees() },
		func(m *entityModelMetadata) { m.metadata.ClearContourGeometry() },
		func(m *entityModelMetadata) { m.metadata.ClearNodes() },
	} {
		if model == nil {
			return false, errors.New("City regeneration reached unavailable common model")
		}
		current, err := model()
		if err != nil {
			return false, err
		}
		if current == nil {
			return false, errors.New("City regeneration reached NULL common model")
		}
		clear(current)
	}
	if err := c.clearAnimationWrappers(); err != nil {
		return false, err
	}
	if fields == nil {
		return false, errors.New("City regeneration reached unavailable process fields")
	}
	layoutDebug := fields.cityLayoutDebug
	c.points[2] = nil
	if layoutDebug != 0 && c.generationCount != 0 {
		return false, nil
	}
	if err := c.graph.clearForRegeneration(); err != nil {
		return false, err
	}
	return true, nil
}
