// SPDX-License-Identifier: MIT
package nap

type plotGeometryDrawBinding struct {
	object   int
	identity CurrentImportIdentity
	geometry CurrentGeometryDrawBorrow
	data     CurrentGeometryDataDrawBorrow
	particle *plotParticleDrawBinding
	family   CurrentRigidDrawClass
	skin     *plotSkinDrawBinding
	shader   *CurrentGeometryShader
	err      error
}

func (s *PlotMetadata) capturePlotContourPublication(index int, tree *CurrentTree, copy *currentCloneLineage) *plotGeometryDrawBinding {
	out := &plotGeometryDrawBinding{object: s.contours[index].Object}
	out.err = s.capturePlotContourPublicationInto(index, tree, copy, out)
	return out
}

func (s *PlotMetadata) capturePlotContourPublicationInto(index int, tree *CurrentTree, copy *currentCloneLineage, out *plotGeometryDrawBinding) error {
	if !s.validMetadataTree() || s.sourceOwner != s || s.source != nil || s.publication != nil ||
		s.phase != plotActorDone || s.deform.active ||
		s.sourceLineage != nil && (s.sourceLineage.busy || s.sourceLineage.failed != nil) {
		return unsupportedCurrent("Plot contour publication requires its completed physical metadata")
	}
	if !s.contours[index].physicalDeformComplete {
		return unsupportedCurrent("Plot contour publication lacks its completed physical initial deformation")
	}
	node, data, err := s.physicalContourRow(index)
	if err != nil {
		return err
	}
	if data.ModifiedStreams() {
		return unsupportedCurrent("Plot contour publication does not admit modified streams")
	}
	if copy == nil || copy.source != s.CurrentTree || copy.tree != tree || copy.animation == nil ||
		!tree.valid(out.object) || copy.animation.avs[node] != tree.nodes[out.object] {
		return unsupportedCurrent("Plot contour publication lost its exact registered Clone correspondence")
	}
	frozen := tree.nodes[out.object].shape
	if frozen == nil || frozen.currentData == nil || !frozen.currentData.snapshot ||
		frozen.currentData.rendererSource != data || frozen.currentData.allocation != data.allocation {
		return unsupportedCurrent("Plot contour publication changed its frozen physical Data correspondence")
	}

	detached := tree.nodes[out.object]
	if !isShaderGeometry(node.record) || node.shader != nil || detached.shader != nil || frozen.currentShader != nil {
		return unsupportedCurrent("Plot contour publication requires physical NULL BC")
	}
	if node.geometry.skin != nil {
		out.skin, err = capturePlotSkinDrawBinding(s.CurrentTree, tree, node, detached)
		if err != nil {
			return err
		}
		if out.skin.data == nil || out.skin.partition == nil || frozen.Bones == 0 || frozen.Bones != len(node.geometry.skin.bones) {
			return unsupportedCurrent("Plot contour publication lost its generated Skin/Data/Partition")
		}
	} else if node.geometry.skinPendingRetain || node.skin != nil || detached.skin != nil || frozen.Bones != 0 {
		return unsupportedCurrent("Plot contour publication changed its NULL B8")
	}
	properties := node.unitProperties
	if properties == nil || !properties.physical || !properties.prepared || properties.retired {
		return unsupportedCurrent("Plot contour publication requires reached physical Properties")
	}
	for _, slot := range [...]int{unitMaterial, unitAlpha, unitTexturing} {
		ref := properties.reached(slot)
		if ref.present() && ref.physicalProperty() == nil && ref.observation == nil {
			return unsupportedCurrent("Plot contour publication cannot promote a headerless property")
		}
	}
	origin := node.currentDrawImport()
	if origin == nil || origin.Identity().IsNull() {
		return unsupportedCurrent("Plot contour publication lost its physical draw association")
	}
	out.data, err = data.DrawBorrow()
	if err != nil {
		return err
	}
	if _, err = out.data.plotContourAllocation(); err != nil {
		return err
	}
	out.geometry, err = borrowCurrentGeometryDraw(node)
	if err != nil {
		return err
	}
	out.identity = origin.Identity()
	return nil
}

type CurrentPlotContourDraw struct {
	rigid *CurrentRigidDrawObservation
	skin  *CurrentSkinCPUDrawObservation
}

func (r *CurrentPlotContourDraw) Rigid() *CurrentRigidDrawObservation {
	if r == nil {
		return nil
	}
	return r.rigid
}

func (r *CurrentPlotContourDraw) SkinCPU() *CurrentSkinCPUDrawObservation {
	if r == nil {
		return nil
	}
	return r.skin
}

func (p *CurrentPlotExecution) CapturePlotContourDraw(publication *PlotMetadata, tree *CurrentTree, item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentPlotContourDraw, bool, error) {
	if p == nil || p.state == nil || p.state.closed || tree == nil || p.state.tree != tree ||
		publication == nil || !publication.validMetadataTree() || publication.phase != plotActorDone ||
		publication.publication == nil || publication.publication.tree != publication.CurrentTree ||
		p.state.publication != publication.publication || p.state.lineage == nil ||
		p.state.lineage.source != publication.CurrentTree || p.state.lineage.tree != tree ||
		p.state.lineage.animation == nil || p.state.effectCall.active {
		return nil, false, unsupportedCurrent("Plot contour DRAW requires its exact open execution/publication")
	}
	var registration *PlotContourRegistration
	for index := range publication.contours {
		if publication.contours[index].Object == item.Object {
			registration = &publication.contours[index]
			break
		}
	}
	if registration == nil {
		return nil, false, nil
	}
	proof := registration.draw
	if proof == nil || proof.object != item.Object {
		return nil, true, unsupportedCurrent("Plot contour DRAW has no physical publication proof")
	}
	if proof.err != nil {
		return nil, true, proof.err
	}
	if err := proof.geometry.Admit(); err != nil {
		return nil, true, err
	}
	if _, err := proof.data.plotContourAllocation(); err != nil {
		return nil, true, err
	}
	if item.Particle || item.LegacyParticle || !item.cull.IsZero() ||
		!tree.valid(item.Object) || !publication.CurrentTree.valid(item.Object) {
		return nil, true, unsupportedCurrent("Plot contour DRAW changed its registered Geometry occurrence")
	}
	node := tree.nodes[item.Object]
	original := publication.CurrentTree.nodes[item.Object]
	if p.state.lineage.animation.avs[original] != node || !node.effectSnapshot || node.effectLifetime != nil ||
		node.geometry != nil || node.geometryProperties != nil || node.replaced || node.origin != nil ||
		node.drawOrigin == nil || node.drawOrigin.rig == nil || node.drawOrigin.Identity() != proof.identity ||
		item.Source != node.drawOrigin.rig.sourcePath || registration.PlotContourGeometry == nil ||
		original.shape == nil || registration.Shape.currentData != original.shape.currentData {
		return nil, true, unsupportedCurrent("Plot contour DRAW lost its detached exact Clone correspondence")
	}
	if node.shader != nil || original.shader != nil || node.shape == nil || node.shape.currentShader != nil || node.shape.Shader != "" {
		return nil, true, unsupportedCurrent("Plot contour DRAW requires its published NULL BC")
	}
	if proof.skin != nil {
		if node.shape.Bones == 0 || node.shape.Bones != original.shape.Bones ||
			!proof.skin.matchesExecution(publication.CurrentTree, tree, original, node) {
			return nil, true, unsupportedCurrent("Plot contour DRAW changed its published Skin/Data/Partition")
		}
	} else if node.skin != nil || original.skin != nil || node.shape.Bones != 0 {
		return nil, true, unsupportedCurrent("Plot contour DRAW requires its published NULL B8")
	}
	data := node.shape.currentData
	if data == nil || !data.snapshot || data.rendererSource != proof.data.data ||
		data.allocation != proof.data.data.allocation || !data.private || data.ModifiedStreams() {
		return nil, true, unsupportedCurrent("Plot contour DRAW changed its frozen physical Data")
	}

	prepare := func(shape *RestShape) (bool, error) {
		if t := shape.Texturing; t == nil || len(t.Textures) == 0 || !t.Textures[0].Enabled || !t.Textures[0].HasTransform {
			return false, nil
		}
		return true, p.PrepareDrawTexture(tree, item.View, item.Object, 0)
	}
	out, err := capturePlotPreparedObservation(tree, item, node, data, proof, eye, basis, prepare)
	if err != nil {
		return nil, true, err
	}
	if proof.skin != nil {
		shader, shaderErr := tree.GeometryShader(item.Object)
		skin := tree.captureSkinCPUDrawObservation(out, item, &currentDrawFamilyCapture{skin: true, shader: shader, shaderErr: shaderErr})
		skin.plotContour = data.allocation
		return &CurrentPlotContourDraw{skin: skin}, true, nil
	}
	return &CurrentPlotContourDraw{rigid: &CurrentRigidDrawObservation{currentDrawObservation: out, plotContour: true}}, true, nil
}

func capturePlotPreparedObservation(tree *CurrentTree, item CurrentDrawObject, node *plotCurrentAV,
	data *CurrentGeometryData, proof *plotGeometryDrawBinding, eye NIFVec3, basis NIFMatrix3Raw, prepare func(*RestShape) (bool, error)) (currentDrawObservation, error) {
	if tree.rigidDrawScratch == nil {
		tree.rigidDrawScratch = new(CurrentShaderDrawScratch)
	}
	scratch := tree.rigidDrawScratch
	defer scratch.Release()
	pose, err := scratch.bind(tree, item.View, item.Object, item.cull)
	if err != nil {
		return currentDrawObservation{}, err
	}
	pose.Viewpoint, pose.CameraBasis = &eye, &basis
	if err = pose.ObserveShaderDraw(); err != nil {
		return currentDrawObservation{}, err
	}
	if len(pose.Shapes) != 1 || pose.Shapes[0].Object != uint32(item.Object) {
		return currentDrawObservation{}, unsupportedCurrent("Plot DRAW lost its reached visible Shape")
	}
	if prepare != nil {
		changed, e := prepare(&pose.Shapes[0])
		if e != nil {
			return currentDrawObservation{}, e
		}
		if changed {
			if err = pose.ObserveShaderDraw(); err != nil {
				return currentDrawObservation{}, err
			}
			if len(pose.Shapes) != 1 || pose.Shapes[0].Object != uint32(item.Object) {
				return currentDrawObservation{}, unsupportedCurrent("Plot texture getter changed the reached Shape")
			}
		}
	}
	effects := &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)}
	properties := &currentPropertyObservationMemo{textures: effects.textures}
	out := currentDrawObservation{occurrence: item, importID: proof.identity, geometry: proof.geometry, data: proof.data}
	out.shape, err = freezePlotExecutionDrawShape(pose.Shapes[0], node, tree, properties)
	if err != nil {
		return currentDrawObservation{}, err
	}
	out.shape.currentData = cloneCurrentGeometry(data, make(map[*CurrentGeometryData]*CurrentGeometryData, 1))
	out.shape.Data = out.shape.currentData.drawData()
	out.shape.Positions, out.shape.Normals = out.shape.Data.Vertices, out.shape.Data.Normals
	out.shape.Coordinates = ShapeModelLocal
	out.transform, out.transformErr = pose.CurrentDrawTransform(out.shape.Object)
	out.world, out.worldErr = pose.CurrentDrawWorld(out.shape.Object)
	out.effectState, out.effectStateErr = tree.CurrentEffectState(item.Object)
	out.environment, out.environmentErr = tree.currentEnvironmentEffectObservation(item.Object, effects)
	out.projected, out.projectedErr = tree.currentProjectedEffectObservations(item.Object, effects)
	out.lightScope, out.lightScopeErr = tree.LightScope(item.Object)
	out.lights, out.lightsErr = tree.CurrentLightBindings(item.Object)
	return out, nil
}

func freezePlotExecutionDrawShape(shape RestShape, node *plotCurrentAV, tree *CurrentTree, memo *currentPropertyObservationMemo) (RestShape, error) {
	state := node.unitProperties
	if state == nil || state.physical || !state.prepared || state.retired {
		return RestShape{}, unsupportedCurrent("Plot contour DRAW lacks its prepared copied Properties")
	}
	capture := func(slot int) (*currentUnitPropertyObservation, error) {
		ref := state.reached(slot)
		if ref.physicalProperty() != nil || ref.propertyPointer != nil || ref.texturingPointer != nil {
			return nil, unsupportedCurrent("Plot contour DRAW cannot export physical property headers")
		}
		if ref.observation != nil || !ref.present() {
			return memo.capture(ref)
		}
		if ref.generated != nil || ref.origin == nil || ref.origin.tree != tree || ref.origin.sourceRoot != nil {
			return nil, unsupportedCurrent("Plot contour DRAW lost its copied property namespace")
		}
		value := currentUnitPropertyObservation{}
		switch slot {
		case unitMaterial:
			material, ok := shape.CurrentUnitMaterial()
			if !ok {
				return nil, unsupportedCurrent("Plot contour DRAW lost its copied material value/counter")
			}
			value.kind, value.material, value.materialRevision = "NiMaterialProperty", &material.Value, material.Revision
		case unitAlpha:
			value.kind, value.alpha = "NiAlphaProperty", shape.Alpha
		case unitTexturing:
			value.kind, value.texturing = "NiTexturingProperty", shape.Texturing
		default:
			return nil, unsupportedCurrent("Plot contour DRAW lacks its retained property observation")
		}
		return memo.copy(value, nil)
	}
	return freezeCurrentDrawShape(shape, capture)
}
