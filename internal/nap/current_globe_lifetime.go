// SPDX-License-Identifier: MIT
package nap

import "errors"

func (g *CurrentGlobe) Reload() error {
	if err := g.Ready(); err != nil {
		return err
	}
	g.surfaceView = nil
	curvature := g.parameters.curvature
	if err := g.sky.rebuild(g.sky.height, curvature, g.inputs.WrapX, g.inputs.WrapY); err != nil {
		return err
	}
	if err := g.terrain.rebuild(g.terrain.height, curvature, g.inputs.WrapX, g.inputs.WrapY); err != nil {
		return err
	}
	for _, c := range g.caps {
		if c == nil {
			return errors.New("globe reload has no cap")
		}
		if err := c.update(g); err != nil {
			return err
		}
	}
	g.dirty = true
	return nil
}

func constructGlobeNode(tree *CurrentTree, field *int, owner *CurrentAVSlot) error {
	id := tree.NewNode("")
	ref, err := tree.AVReference(id)
	if err != nil {
		return err
	}
	err = owner.Set(ref)
	if owner.Borrow() == ref {
		*field = id
	}
	return err
}

func (g *CurrentGlobe) dropGlobeAV(field *int, owner *CurrentAVSlot) error {
	if *field >= 0 && owner.Borrow().IsNull() {
		return errors.New("Globe Node release lost its actual owning slot")
	}
	if err := owner.Clear(); err != nil {
		return err
	}
	*field = -1
	return nil
}
func (g *CurrentGlobe) retireGrid(grid **currentGlobeGrid) error {
	if *grid == nil {
		return nil
	}
	q := *grid
	q.height = globeHeight{}
	if q.geometry >= 0 && q.geometryOwner.Borrow().IsNull() {
		return errors.New("Globe grid release lost its actual +60 owning slot")
	}

	if err := q.geometryOwner.Clear(); err != nil {
		return err
	}
	q.geometry = -1
	q.data = nil
	*grid = nil
	return nil
}
func (g *CurrentGlobe) retireCap(slot **currentGlobeCap) error {
	c := *slot
	if c == nil {
		return nil
	}

	if c.overlay >= 0 && c.overlayOwner.Borrow().IsNull() {
		return errors.New("Globe cap overlay release lost its actual owning slot")
	}
	if err := c.overlayOwner.Clear(); err != nil {
		return err
	}
	c.overlay = -1
	if err := g.dropGlobeAV(&c.wrapper, &c.wrapperOwner); err != nil {
		return err
	}
	if c.working >= 0 && c.workingOwner.Borrow().IsNull() {
		return errors.New("Globe cap working release lost its actual owning slot")
	}
	if err := c.workingOwner.Clear(); err != nil {
		return err
	}
	c.working = -1
	if err := c.originalTexture.Clear(); err != nil {
		return err
	}
	c.rows = [10][]uint16{}
	c.equator = nil
	*slot = nil
	return nil
}

func (g *CurrentGlobe) Retire(unregister func() error) (err error) {
	if g == nil || g.retired {
		return nil
	}
	if g.layerMapCall != nil {
		return errors.Join(unsupportedCurrent("Globe retirement must retain its unfinished layer Map call"), g.layerMapCall.failure)
	}
	if g.retirementAttempted {
		return errors.Join(errors.New("Globe retirement already attempted"), g.retirementFailure)
	}

	if err = finishGlobeMapCleanupCause(g.failure); err != nil {
		return errors.Join(g.failure, err)
	}
	g.retirementAttempted = true
	g.surfaceView = nil
	defer func() { g.retirementFailure = err }()
	if unregister == nil {
		return errors.New("Globe retirement lacks its Detail callback owner")
	}
	if err = unregister(); err != nil {
		return err
	}
	if err = g.dropGlobeAV(&g.land, &g.landOwner); err != nil {
		return err
	}
	if g.light >= 0 && g.lightOwner.Borrow().IsNull() {
		return errors.New("Globe B8 release lost its actual owning slot")
	}

	if err = g.lightOwner.Clear(); err != nil {
		return err
	}
	g.light = -1
	if err = g.dropGlobeAV(&g.capGroup, &g.capGroupOwner); err != nil {
		return err
	}
	if err = g.retireGrid(&g.sky); err != nil {
		return err
	}
	if err = g.retireGrid(&g.terrain); err != nil {
		return err
	}
	if err = g.retireCap(&g.caps[0]); err != nil {
		return err
	}
	if err = g.retireCap(&g.caps[1]); err != nil {
		return err
	}

	if g.night != nil && g.nightOwner.Borrow().IsNull() {
		return errors.New("Globe B4 release lost its actual owning slot")
	}
	if err = g.nightOwner.Clear(); err != nil {
		return err
	}
	g.night = nil
	if err = g.dropGlobeAV(&g.clouds, &g.cloudsOwner); err != nil {
		return err
	}
	if err = g.dropGlobeAV(&g.root, &g.rootOwner); err != nil {
		return err
	}

	for _, p := range g.properties {
		if p != nil {
			if err = deleteUnownedGeneratedProperty(*p); err != nil {
				return keepGeneratedPropertyLocals(err, g.properties...)
			}
		}
	}
	g.properties = nil
	g.retired = true
	g.initialized = false
	return nil
}
