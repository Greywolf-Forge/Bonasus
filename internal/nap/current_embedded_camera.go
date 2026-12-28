// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type CurrentEmbeddedCamera struct {
	tree   *CurrentTree
	object int
	av     CurrentAVReference
}

func (s *CurrentTree) NewEmbeddedCamera() (*CurrentEmbeddedCamera, error) {
	id, n, err := s.newCamera(true)
	if err != nil {
		return nil, err
	}
	return &CurrentEmbeddedCamera{tree: s, object: id, av: CurrentAVReference{node: n}}, nil
}

func (c *CurrentEmbeddedCamera) receiver() (*plotCurrentAV, *currentAVLifetime, error) {
	if c == nil || c.tree == nil || c.tree.observation || c.av.node == nil ||
		c.object < 0 || c.object >= len(c.tree.nodes) || c.tree.nodes[c.object] != c.av.node {
		return nil, nil, errors.New("embedded Camera has no physical owner storage")
	}
	n := c.av.node
	if n.effectSnapshot || n.replaced || n.record == nil || n.record.Type != "NiCamera" ||
		n.camera == nil || n.effectLifetime == nil || n.effectLifetime.namespace != c.tree {
		return nil, nil, unsupportedCurrent("embedded Camera lost its physical AV constructor")
	}
	return n, n.effectLifetime, nil
}

func (c *CurrentEmbeddedCamera) live() (*plotCurrentAV, error) {
	n, state, err := c.receiver()
	if err != nil {
		return nil, err
	}
	if state.terminal || state.retired {
		return nil, unsupportedCurrent("embedded Camera is at terminal phase %s", state.phase)
	}
	return n, nil
}

func (c *CurrentEmbeddedCamera) SetLocal(translation [3]float32, rotation [9]float32) error {
	n, err := c.live()
	if err != nil {
		return err
	}
	n.local.Translation = translation
	n.local.Rotation = rotation
	return nil
}

func (c *CurrentEmbeddedCamera) SetViewport(viewport [4]float32) error {
	n, err := c.live()
	if err != nil {
		return err
	}
	n.camera.Viewport = viewport
	return nil
}

func (c *CurrentEmbeddedCamera) Update(time float32, controllers bool) error {
	if _, err := c.live(); err != nil {
		return err
	}
	return c.tree.Update(c.object, CurrentUpdate{Time: time, VisitHidden: true, Controllers: controllers})
}

func (c *CurrentEmbeddedCamera) State() (CurrentCameraState, error) {
	if _, err := c.live(); err != nil {
		return CurrentCameraState{}, err
	}
	return c.tree.CurrentCamera(c.object)
}

func (c *CurrentEmbeddedCamera) World() (lsystem.DefinitionTransform, error) {
	if _, err := c.live(); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return c.tree.World(c.object)
}

func (c *CurrentEmbeddedCamera) Destroy() error {
	n, state, err := c.receiver()
	if err != nil {
		return err
	}
	if state.references != 0 {
		return unsupportedCurrent("embedded Camera direct terminal requires ref0, got %d", state.references)
	}
	if state.retired {
		return nil
	}

	if currentAVShadowMaterialPending(n) {
		return unsupportedCurrent("CURRENT AV destructor must finish the pending Unit shadow material call")
	}
	if n.unitProperties != nil && n.unitProperties.copyPending != nil {
		return unsupportedCurrent("CURRENT AV destructor must finish its pending property copy")
	}
	if !state.terminal {
		state.terminal = true
		state.phase = "properties"
	}
	return destroyCurrentAVBase(n, state)
}
