//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (w *Window) captureWaterPlot(n *plotNodes, scope presentation.WaterPlotScope) (*presentation.WaterPlotDraw, error) {
	if err := n.requireWaterPlotOwner(scope); err != nil {
		return nil, err
	}
	c := n.current
	visible, err := n.prepareParentDraw(scope.Camera)
	if err != nil {
		return nil, err
	}
	rows := make([]presentation.WaterPlotRow, 0)
	var lights presentation.WaterPlotLights
	if n.host != nil {
		lights = presentation.WaterPlotLights{Sun: n.host.Sun, Unit: n.host.UnitLight, Mech: n.host.MechLight}
	}
	if !visible {
		return presentation.NewWaterPlotDraw(scope, int32(n.parentClass), c.parentExecution, rows, lights)
	}
	camera := scope.Camera.CurrentShaderDrawCamera()
	eye := nap.NIFVec3{X: camera.Eye[0], Y: camera.Eye[1], Z: camera.Eye[2]}
	basis := nap.NIFMatrix3Raw(camera.Basis)
	capture := func(item nap.CurrentDrawObject) error {
		contourRow, contour, err := c.parentExecution.CapturePlotContourDraw(c.source.Parent, c.parent, item, eye, basis)
		if err != nil {
			return waterPlotOccurrenceError(item, 0, false, err)
		}
		var row presentation.WaterPlotRow
		if contour {
			row, err = presentation.NewWaterPlotContourRow(contourRow)
		} else {

			var source *nap.CurrentPlotSourceDrawObservation
			source, err = c.parentExecution.CapturePlotSourceDrawWithReader(c.source.Parent, c.parent, item, eye, basis, plotSourceTextureReader)
			if err != nil {
				return waterPlotOccurrenceError(item, 0, false, err)
			}
			row, err = presentation.NewWaterPlotSourceRow(source)
			if err != nil {
				return waterPlotOccurrenceError(item, source.Class(), source != nil, err)
			}
		}
		class, known := row.SourceClass()
		if err != nil {
			return waterPlotOccurrenceError(item, class, known, err)
		}
		if row.Occurrence() != item {
			return waterPlotOccurrenceError(item, class, known, errors.New("water Plot DRAW changed its physical occurrence"))
		}
		rows = append(rows, row)
		return nil
	}
	err = c.parent.VisitCurrentDrawObjects(c.parent.Root(), func(item nap.CurrentDrawObject) error {
		return w.isolateRefusedShape(item, capture(item))
	})
	if err != nil {
		return nil, err
	}
	return presentation.NewWaterPlotDraw(scope, int32(n.parentClass), c.parentExecution, rows, lights)
}

func (n *plotNodes) admitWaterPlot(scope presentation.WaterPlotScope, draw *presentation.WaterPlotDraw) error {
	if n == nil || draw.RowCount() < 0 || draw.Scope != scope || int(draw.RenderClass) != n.parentClass {
		return errors.New("Water Plot changed its reached scope, class or completed range")
	}
	if err := n.requireWaterPlotOwner(scope); err != nil {
		return err
	}
	if !draw.SameExecution(n.current.parentExecution) {
		return errors.New("Water Plot changed its physical Parent execution")
	}
	for i := 0; i < draw.RowCount(); i++ {
		rigid, skin, named := draw.OrderedRow(i)
		var item nap.CurrentDrawObject
		var err error
		switch {
		case draw.Particle(i) != nil:
			particle := draw.Particle(i)
			item = particle.Occurrence()
			err = particle.GeometryBorrow().Admit()
		case draw.LegacyParticle(i) != nil:
			particle := draw.LegacyParticle(i)
			item = particle.Occurrence()
			err = particle.GeometryBorrow().Admit()
		case rigid != nil && skin == nil && named == nil:
			item = rigid.Occurrence()
			err = currentWaterPlotRigidBorrows(rigid)
		case skin != nil && rigid == nil && named == nil:
			item = skin.Occurrence()
			err = currentPlotDefaultSkinBorrows(skin)
		case named != nil && rigid == nil && skin == nil:
			item = named.Occurrence()

			err = currentNamedSkinPacketDrawBorrows(named)
		default:
			return errors.New("Water Plot lost its exclusive reached row")
		}
		if err != nil {
			class, known := draw.SourceClass(i)
			return waterPlotOccurrenceError(item, class, known, err)
		}
	}
	return nil
}

func (n *plotNodes) requireWaterPlotOwner(scope presentation.WaterPlotScope) error {
	if n == nil || !scope.Valid() {
		return errors.New("Water Plot has no valid Parent scope")
	}
	c := n.current
	if c == nil || c.released || c.parentExecution == nil || c.parent == nil || c.source == nil || c.source.Parent == nil ||
		c.publicationKey != (plotActorPublicationKey{scope.Owner.Serial, scope.Owner.Generation}) {
		return errors.New("Water Plot lost its exact live Parent")
	}
	if _, err := c.parentExecution.RootWorldTranslation(c.source.Parent, c.parent); err != nil {
		return err
	}
	return nil
}

func waterPlotOccurrenceError(item nap.CurrentDrawObject, class nap.CurrentRigidDrawClass, known bool, err error) error {
	if known {
		return fmt.Errorf("Water Plot source=%q object=%d class=%d: %w", item.Source, item.Object, class, err)
	}
	return fmt.Errorf("Water Plot source=%q object=%d class=unobserved: %w", item.Source, item.Object, err)
}

func currentWaterPlotRigidBorrows(row *nap.CurrentRigidDrawObservation) error {
	if row == nil || row.IsCommonContour() || row.IsProjectedCommonContour() {
		return errors.New("Water Plot lost its SOURCE or Plot contour occurrence")
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	data, err := row.DataBorrow()
	if err != nil {
		return err
	}
	return data.Admit()
}

func currentPlotDefaultSkinBorrows(row *nap.CurrentSkinCPUDrawObservation) error {
	if row == nil {
		return errors.New("Plot lost its DefaultSkin row")
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return err
	}
	if shader != nil || row.SkinInstance() == nil {
		return errors.New("Plot DefaultSkin changed its physical B8/BC")
	}
	skin, err := row.SkinRendererBorrow()
	if err != nil {
		return err
	}
	if err = skin.Admit(); err != nil {
		return err
	}
	data, err := row.DataBorrow()
	if err != nil {
		return err
	}
	if err = data.Admit(); err != nil {
		return err
	}
	return row.GeometryBorrow().Admit()
}
