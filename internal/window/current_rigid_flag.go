//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type namedRow interface {
	GeometryShader() (*nap.CurrentGeometryShader, error)
	GeometryShaderSelection() (nap.CurrentShaderSelection, bool, error)
	ApplyObservedGlobalVector(*nap.CurrentShaderTechnique, int) error
	DataBorrow() (nap.CurrentGeometryDataDrawBorrow, error)
	DrawTransform() ([12]float64, error)
	DrawWorld() (lsystem.DefinitionTransform, error)
}

type treeNamedRow struct {
	tree   *nap.CurrentTree
	pose   *nap.Pose
	object int
}

func (r treeNamedRow) GeometryShader() (*nap.CurrentGeometryShader, error) {
	return r.tree.GeometryShader(r.object)
}

func (r treeNamedRow) GeometryShaderSelection() (nap.CurrentShaderSelection, bool, error) {
	return r.tree.GeometryShaderSelection(r.object)
}

func (r treeNamedRow) ApplyObservedGlobalVector(t *nap.CurrentShaderTechnique, index int) error {
	return t.ApplyGlobalVector(index)
}

func (r treeNamedRow) DataBorrow() (nap.CurrentGeometryDataDrawBorrow, error) {
	data, err := r.tree.GeometryData(r.object)
	if err != nil {
		return nap.CurrentGeometryDataDrawBorrow{}, err
	}
	return data.DrawBorrow()
}

func (r treeNamedRow) DrawTransform() ([12]float64, error) {
	return r.pose.CurrentDrawTransform(uint32(r.object))
}

func (r treeNamedRow) DrawWorld() (lsystem.DefinitionTransform, error) {
	return r.pose.CurrentDrawWorld(uint32(r.object))
}

type liveNamedRow struct{ namedRow }

func (r liveNamedRow) ApplyObservedGlobalVector(t *nap.CurrentShaderTechnique, index int) error {
	return t.ApplyGlobalVector(index)
}

func isCurrentFlag(t *nap.CurrentShaderTechnique) bool {
	return t != nil && t.Source().EffectSHA256 == currentFlagEffectSHA
}

func movingMap(sh *nap.RestShape, slot int) bool {
	return sh.Texturing != nil && slot < len(sh.Texturing.Textures) && sh.Texturing.Textures[slot].Enabled && sh.Texturing.Textures[slot].HasTransform
}

func (p *currentUnitProgram) rigidSelection() nap.CurrentShaderSelection {
	if p.fx != nil {
		return p.fx.selection
	}
	if p.mechFixed != nil {
		return p.mechFixed.selection
	}
	return p.flag.selection
}

func (c currentDrawContext) bindNamedRow(row namedRow, parent nodeRef, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, class int32) error {
	if c.window == nil || row == nil || shape == nil || part == nil || program == nil || program.flag == nil && program.mechFixed == nil && program.fx == nil {
		return errors.New("named rigid row lacks its part or program")
	}
	selection := program.rigidSelection()
	data := shape.CurrentGeometryData()
	if data == nil || shape.Bones != 0 {
		return errors.New("named rigid row lost its Data")
	}
	if _, err := data.SourceAllocation(); err != nil {
		return err
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err
	}
	if err = borrow.Admit(); err != nil {
		return err
	}
	held, err := borrow.RendererData()
	if err != nil {
		return err
	}
	if held == nil || data.ModifiedStreams() {

		if err = program.pool.setCurrentUnitVertexProcessing(selection.SoftwareVertexProcessingRequested); err != nil {
			return err
		}
		if err = program.prepareSelectedBind(selection.Technique); err != nil {
			return err
		}
		local := *shape
		local.Data = data.Value()
		local.Positions, local.Normals, local.Coordinates = local.Data.Vertices, local.Data.Normals, nap.ShapeModelLocal
		layer, slot := plotUnitLayer, 0
		if c.privateCamera != nil || c.privateModel != nil || c.mapObject {
			layer = ordinarySceneLayer
		}
		if program.mechFixed != nil {
			slot = 2
		}
		return c.bindNamedSoftwareGeometry(row, &local, part, class, slot, parent, layer)
	}

	resident, ok := held.(*residentGeometry)
	if !ok || resident == nil || resident.pool != program.pool || resident.native == nil || !resident.GeometryReady() {
		return &nap.UnsupportedCurrent{Operation: "named rigid draw requires its ready retained SOURCE Data lease"}
	}
	if int(shape.Data.VertexCount) != resident.vertices || len(shape.Data.TriangleIndices) == 0 || len(shape.Data.TriangleIndices)%3 != 0 {
		return errors.New("named rigid draw lost its resident SOURCE layout metadata")
	}
	world, err := row.DrawTransform()
	if err != nil {
		return err
	}
	if err = c.bindCurrentNamedRigidResident(parent, shape, part, program, selection, resident, world, class); err != nil || c.sourceClip == nil {
		return err
	}
	s := scene{w: c.window}
	c.sourceClip.publish(&s, part)
	return s.err
}

func (c currentDrawContext) appendTreeFlag(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, class int32) error {
	light := pass.unitLight
	if c.privateModel != nil {
		light = c.privateModel.UnitLight
	} else if err := pass.prepareMapTexture(pose, item, shape, 0); err != nil {
		return err
	}
	if pose.Viewpoint == nil || pose.CameraBasis == nil {
		return unboundCurrentFlag("requires the camera of this draw")
	}
	camera := nap.CurrentShaderDrawCamera{Eye: [3]float32{pose.Viewpoint.X, pose.Viewpoint.Y, pose.Viewpoint.Z}, Basis: *pose.CameraBasis}
	row := &packetFlagInputs{treeNamedRow{tree: tree, pose: pose, object: item.Object}, camera}
	return c.appendRigidFlag(pass, row, item, shape, light, class)
}

func (c currentDrawContext) appendRigidFlag(pass *currentUnitDrawPass, row *packetFlagInputs, item nap.CurrentDrawObject, shape *nap.RestShape, light *nap.CurrentLightCapture, class int32) error {
	w := c.window
	c.mapObject, c.unitParent = true, c.parent
	return w.appendCurrentRigidPart(pass, item, shape, func(_ *nap.RestShape, part *spatialPart) (cachedTexture, error) {
		previous := part.currentProgram.currentMaterialBase()
		base, err := w.selectCurrentFlagDrawProgram(item.Source, shape, previous)
		if err != nil {
			return cachedTexture{}, err
		}
		program := base
		if c.sourceClip != nil {
			if program, err = base.sourceClipProgram(*c.sourceClip); err != nil {
				return cachedTexture{}, err
			}
			program.texture = base.texture
		}
		if part.currentProgram != program {
			w.releaseCurrentPart(part)
			part.currentProgram = program
		}
		if err = c.bindNamedRow(row, c.parent, shape, part, program, class); err != nil {
			return cachedTexture{}, err
		}
		if err = w.publishFlagSamplers(row, nil, shape, part, program, light, nil, &pass.report.Textures); err != nil {
			return cachedTexture{}, err
		}
		return cachedTexture{}, w.showNamedPart(part)
	})
}

func (c currentDrawContext) appendTreeFlagSkin(pass *currentUnitDrawPass, live currentUnitNamedSkinTreeOperands, item nap.CurrentDrawObject, key currentUnitGeometry, class int32) error {
	if live.pose.Viewpoint == nil || live.pose.CameraBasis == nil {
		return unboundCurrentFlag("software draw requires the active camera")
	}
	eye := live.pose.Viewpoint
	camera := nap.CurrentShaderDrawCamera{Eye: [3]float32{eye.X, eye.Y, eye.Z}, Basis: *live.pose.CameraBasis}
	row, err := captureNamedSkinRow(live, item, camera, &key)
	if err != nil {
		return err
	}
	p, err := c.window.selectCurrentFlagDrawProgram(item.Source, live.shape, nil)
	if err != nil {
		return err
	}
	hw, err := row.CurrentSkinHardwareWithCapabilities(p.pool.currentSkinCapabilities, p)
	if err != nil {
		return err
	}
	if hw {
		return unboundCurrentFlag("selected the hardware partition receiver")
	}
	profile, err := p.pool.SkinCPUProjection()
	if err != nil {
		return err
	}
	shape, err := row.SoftwareShape(profile)
	if err != nil {
		return err
	}
	if shape.Object != live.shape.Object {
		return errors.New("Flag software Skin changed its Geometry")
	}
	if len(shape.Positions) == 0 || len(shape.Data.TriangleIndices) == 0 {
		return nil
	}
	key.partition = -1
	part, err := c.namedSkinPart(pass, key, p)
	if err != nil {
		return err
	}
	if err = c.bindNamedSoftwareGeometry(row, &shape, part, class, 0, c.parent, ordinarySceneLayer); err != nil {
		return err
	}
	light := pass.unitLight
	if c.privateModel != nil {
		light = c.privateModel.UnitLight
	}
	input := &packetFlagInputs{treeNamedRow{tree: live.tree, pose: live.pose, object: item.Object}, camera}
	if err = c.window.publishFlagSamplers(input, nil, &shape, part, p, light, nil, &pass.report.Textures); err != nil {
		return err
	}
	if err = c.window.showNamedPart(part); err != nil {
		return err
	}
	if err = pass.completePart(part, shape.Alpha); err != nil {
		return err
	}
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += len(shape.Data.TriangleIndices) / 3
	return nil
}

func (w *Window) showNamedPart(part *spatialPart) error {
	s := scene{w: w}
	s.set(part.node, "set_visible", true)
	part.visible = s.err == nil
	return s.err
}
