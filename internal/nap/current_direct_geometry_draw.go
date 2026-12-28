// SPDX-License-Identifier: MIT
package nap

import (
	"slices"

	"bonasusx5/internal/lsystem"
)

func (r CurrentAVReference) WithCurrentDirectSourceDraw(consume func(CurrentSourceDrawMaterial) error) error {
	if consume == nil {
		return unsupportedCurrent("direct SOURCE Geometry requires its synchronous receiver")
	}
	node, err := currentExplicitStateGeometry(r)
	if err != nil {
		return err
	}
	tree, object, err := (CurrentEffectReference{node: node}).retainedOwner()
	if err != nil {
		return err
	}
	origin := node.origin
	if origin.Identity().IsNull() || origin.rig == nil || tree.observation {
		return unsupportedCurrent("direct SOURCE Geometry lacks its physical import authority")
	}
	index := slices.Index(tree.imports, origin)
	if index < 0 {
		return unsupportedCurrent("direct SOURCE Geometry lost its actual import slot")
	}
	g := node.geometry
	if g.directSourceMaterial != nil {
		return (CurrentSourceDrawMaterial{state: g.directSourceMaterial}).fail(unsupportedCurrent("direct SOURCE Geometry already has an active call"))
	}
	if c := tree.ordinaryCull; c != nil && c.sourceMaterial != nil && c.sourceMaterial.node == node {
		return (CurrentSourceDrawMaterial{state: c.sourceMaterial}).fail(unsupportedCurrent("direct SOURCE Geometry overlaps its current Cull material borrow"))
	}

	item := CurrentDrawObject{Object: object, Source: origin.rig.sourcePath,
		View:     CurrentView{Import: index, Root: object, Space: -1},
		Particle: node.particle(), LegacyParticle: node.legacyParticle()}
	state := &currentSourceDrawMaterialState{tree: tree, item: item, node: node,
		life: node.effectLifetime, geometry: g, importID: origin.Identity(), direct: true}
	execution := CurrentSourceDrawMaterial{state: state}
	g.directSourceMaterial = state
	defer func() {
		g.directSourceMaterial = nil
		*state = currentSourceDrawMaterialState{closed: true}
	}()
	if err := execution.check(); err != nil {
		return err
	}
	if err := consume(execution); err != nil {
		return err
	}
	return state.failure
}

func (e CurrentSourceDrawMaterial) ClassifyPhysicalGeometry() (CurrentRigidDrawClass, error) {
	if err := e.check(); err != nil {
		return 0, e.fail(err)
	}
	if !e.state.direct {
		return 0, e.fail(unsupportedCurrent("physical direct classification requires its raw Geometry call"))
	}
	family, err := classifyCurrentPhysicalGeometry(e.state.tree, e.state.node)
	return family, e.fail(err)
}

func (e CurrentSourceDrawMaterial) CaptureRigidDraw() (*CurrentRigidDrawObservation, error) {
	if err := e.beginCapture(); err != nil {
		return nil, err
	}
	s := e.state
	if !s.direct {
		return nil, e.fail(unsupportedCurrent("direct rigid capture requires its raw Geometry call"))
	}
	family, err := classifyCurrentPhysicalGeometry(s.tree, s.node)
	if err != nil {
		return nil, e.fail(err)
	}
	if family != CurrentRigidDrawSource {
		return nil, e.fail(unsupportedCurrent("direct rigid capture requires physical SOURCE with NULL B8/BC"))
	}
	shape := s.node.currentShape()
	shape.Object = uint32(s.item.Object)
	projected := []RestShape{shape}
	var files [][]string
	if err := projectCurrentDrawProperties(s.tree, projected, &files); err != nil {
		return nil, e.fail(err)
	}
	out, err := s.tree.captureCurrentDefaultDrawOperands(s.item, nil, currentContourDrawNone,
		s.node, s.node.origin, projected[0],
		func() ([12]float64, error) { return currentWorldTransform(s.node.world), nil },
		func() (lsystem.DefinitionTransform, error) { return s.node.world, nil })
	if err != nil {
		return nil, e.fail(err)
	}
	row := &CurrentRigidDrawObservation{currentDrawObservation: out}
	e.rememberSurface(row.shape, nil, true)
	return row, nil
}

func currentWorldTransform(transform lsystem.DefinitionTransform) (value [12]float64) {
	raw := rawPlotTransform(transform)
	world := matrix(&raw)
	copy(value[:9], world.basis[:])
	copy(value[9:], world.t[:])
	return value
}
