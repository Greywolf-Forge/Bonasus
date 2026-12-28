//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/terrain"
)

func (c *cityLSystemRuntime) prepareLayoutPoseAndCut(in cityPreparationInputs) error {
	layoutSize, err := in.detail("CITY_LAYOUT_SIZE")
	if err != nil {
		return err
	}
	if in.plotPoint == nil {
		return errors.New("City layout reached unavailable plot-point SDK call")
	}
	point, err := in.plotPoint()
	if err != nil {
		return err
	}
	definition := c.library.definition
	rootWidth := definition.Geometry.Nodes[definition.Geometry.Root].Dimensions.Width
	if in.plotSize == nil {
		return errors.New("City layout reached unavailable second PLOT_SIZE")
	}
	plotSize, err := in.plotSize()
	if err != nil {
		return err
	}
	precision := definition.Geometry.Precision
	scale, err := lsystem.CityRootScale(plotSize, layoutSize, rootWidth, precision)
	if err != nil {
		return err
	}
	if in.ground == nil {
		return errors.New("City layout reached unavailable Landscape floor/map")
	}
	water, height, err := in.ground(point)
	if err != nil {
		return err
	}
	height = lsystem.CityRootHeight(height, water)
	twist, err := in.detail("CITY_TWIST")
	if err != nil {
		return err
	}
	world, err := lsystem.CityRootWorld(point, height, scale, twist)
	if err != nil {
		return err
	}
	c.pose.World = world

	tree, node, err := c.graph.node.Borrow().Resolve()
	if err != nil {
		return err
	}
	bodyWorld, err := tree.World(node)
	if err != nil {
		return err
	}
	inverse, err := lsystem.InverseInstanceTransform(bodyWorld, precision)
	if err != nil {
		return err
	}
	relative, err := lsystem.ComposeInstanceTransform(inverse, world, precision)
	if err != nil {
		return err
	}
	if err := lsystem.ValidateInstanceTransform(relative); err != nil {
		return err
	}
	c.pose.RelativeToBody = relative
	if err := c.instances.RegisterRootFrontier(); err != nil {
		return err
	}

	if c.preparationCut != nil {
		return errors.New("City layout already owns a stopped direct-cut allocation")
	}
	c.preparationCut = new(lsystem.Circle)
	treeCutScale, err := in.detail("CITY_TREECUT_SCALE")
	if err != nil {
		return err
	}
	plotSize, err = in.plotSize()
	if err != nil {
		return err
	}
	radius, err := lsystem.CityDirectCutRadius(plotSize, treeCutScale, precision)
	if err != nil {
		return err
	}
	c.preparationCut.Center = point
	c.preparationCut.Kind = 5
	c.preparationCut.Radius = radius
	if math.IsNaN(float64(radius)) || math.IsInf(float64(radius), 0) {
		return errors.New("City direct-cut radius store exceeds finite source domain")
	}
	if in.model == nil {
		return errors.New("City direct cut reached unavailable current common model")
	}
	model, err := in.model()
	if err != nil {
		return err
	}
	if model == nil {
		return errors.New("City direct cut reached NULL common model")
	}
	if err := model.metadata.AppendCutRecord(c.preparationCut); err != nil {
		return err
	}
	c.preparationCut = nil
	return nil
}

func (h *services) cityGroundHeights(point [2]float32) (float32, float32, error) {
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return 0, 0, errors.New("City layout lacks its current Landscape floor/map")
	}
	water := relief.WaterElevation()
	height, err := relief.HeightAt([3]float32{point[0], point[1], 0}, false)
	return water, height, err
}
