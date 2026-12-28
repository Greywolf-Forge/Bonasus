//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) beginCurrentWorldFlag(flag *worldFlagFigure, frame uint64) (currentUnitDrawPass, error) {
	if flag == nil || flag.body.current == nil {
		return currentUnitDrawPass{}, errors.New("Flag draw lacks its existing renderer figure")
	}
	pass, err := l.beginRetainedFigure(&flag.body, frame, UnitFigureReport{WorldFlag: true, Serial: flag.report.Serial})
	if err != nil {
		return currentUnitDrawPass{}, err
	}
	pass.flag = flag
	flag.report.Main.Shapes, flag.report.Main.Triangles = 0, 0
	flag.report.CoinActor.Shapes, flag.report.Glow.Shapes = 0, 0
	flag.report.Main.Visible, flag.report.Glow.Visible = false, false
	return pass, nil
}

func currentWorldFlagPartRole(current *presentation.WorldFlagCurrent, view nap.CurrentView) (worldFlagPartRole, nap.CurrentActorView, error) {
	switch view.Import {
	case current.Main.Import:
		return worldFlagMain, current.MainActor, nil
	case current.Coin.Import:
		return worldFlagCoin, current.CoinActor, nil
	case current.Glow.Import:
		return worldFlagGlow, current.MainActor, nil
	default:
		return 0, nap.CurrentActorView{}, &nap.UnsupportedCurrent{Operation: "Flag draw reached an unqualified attached import"}
	}
}

func currentWorldFlagCamera(pose *nap.Pose, camera presentation.WorldFrame) {
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	pose.Viewpoint, pose.CameraBasis = &eye, &basis
}

func (l *Land) appendCurrentWorldFlag(pass *currentUnitDrawPass, draw *presentation.WorldFlagCurrentDraw, camera presentation.WorldFrame, shift vec3, plotSize float32) (bool, error) {
	return l.appendCurrentWorldFlagObserved(pass, draw, camera, shift, plotSize, nil)
}

func (l *Land) appendCurrentWorldFlagObserved(pass *currentUnitDrawPass, draw *presentation.WorldFlagCurrentDraw, camera presentation.WorldFrame, shift vec3, plotSize float32, observe currentFlagDrawObserver) (complete bool, drawErr error) {
	if observe != nil {
		defer func() {
			fields := map[string]any{"Complete": complete}
			if pass != nil {
				fields["Partial"] = slices.Clone(pass.report.Partial)
				fields["PrefixReached"], fields["PrefixShapes"], fields["PrefixTriangles"] = pass.reached, pass.report.Shapes, pass.report.Triangles
			}
			observe(currentFlagDrawEvent{Stage: "draw-result", Fields: fields, Error: drawErr})
		}()
	}
	if pass == nil || pass.flag == nil || !pass.report.WorldFlag || draw == nil {
		return false, errors.New("Flag DRAW lacks its typed physical figure cursor")
	}
	if err := draw.ValidateProjection(); err != nil {
		return false, err
	}
	current := draw.State.Current
	if packet := draw.Packet; packet != nil {
		header, err := packet.Header()
		if err != nil {
			return false, err
		}
		if packet.Camera() != camera {
			return false, errors.New("Flag packet lost its exact immutable camera")
		}
		current = &header
	}
	if draw.State.Serial != pass.report.Serial || draw.State.PlotSize != plotSize {
		return false, errors.New("Flag DRAW changed its physical plot holder or landscape scale")
	}
	flag := pass.flag
	flag.observeState(draw.State)
	flag.mainActor, flag.coinActor = current.MainActor, current.CoinActor
	flag.report.Frame, flag.report.Main.Time = pass.frame, current.Time
	flag.report.Main.NIF, flag.report.CoinActor.NIF, flag.report.Glow.NIF = current.MainFile, current.CoinFile, current.GlowFile
	flag.report.CoinActor.Layers = slices.Clone(current.CoinLayers)
	pass.report.NIF, pass.report.KFM = current.MainNIF, current.MainKFM
	if draw.Packet != nil {
		return l.appendCurrentWorldFlagPacketObserved(pass, draw, current, shift, plotSize, observe)
	}
	tree := current.Tree
	hideFailed := false
	rowIndex := 0
	err := tree.VisitCurrentDrawObjects(current.Outer, func(item nap.CurrentDrawObject) (err error) {
		var rowObserve currentFlagDrawObserver
		if observe != nil {
			rowObserve = currentFlagRowObserver(observe, pass, item, rowIndex, "legacy")
			rowIndex++
			rowObserve(currentFlagDrawEvent{Stage: "row-begin"})
		}
		var part *spatialPart
		var rowDrawErr, rowHideErr error
		if rowObserve != nil {
			defer func() {
				currentFlagObserveRowResult(rowObserve, part, true, rowDrawErr, rowHideErr, err)
			}()
		}
		defer func() {
			rowDrawErr = err
			if err == nil || part == nil {
				return
			}

			part.visible = false
			if part.node != nil {
				s := scene{w: l.window}
				s.set(part.node, "set_visible", false)
				rowHideErr = s.err
				if s.err != nil {
					hideFailed = true
					err = errors.Join(err, s.err)
				}
			}
		}()
		if item.Particle {
			return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Flag CURRENT particle%d needs its actual typed receiver", item.Object)}
		}
		if item.View.Root != current.Outer || item.View.Space != -1 {
			return errors.New("Flag traversal lost its actual world-space outer view")
		}
		role, actor, err := currentWorldFlagPartRole(current, item.View)
		if err != nil {
			return err
		}
		started := l.window.assetStart()
		pose, err := tree.InstanceForShaderDrawObject(item.View, item.Object)
		l.window.unitDrawWork.ViewConstruct.record(started, 0, err != nil)
		if err != nil {
			return err
		}
		currentWorldFlagCamera(pose, camera)
		started = l.window.assetStart()
		err = pose.ObserveShaderDraw()
		l.window.unitDrawWork.ViewObserve.record(started, 0, err != nil)
		if err != nil {
			return err
		}
		if len(pose.Shapes) != 1 || pose.Shapes[0].Object != uint32(item.Object) {
			return errors.New("Flag traversal lost its exact reached Geometry")
		}
		shape := &pose.Shapes[0]
		shader, err := tree.GeometryShader(item.Object)
		if rowObserve != nil {
			rowObserve(currentFlagDrawEvent{Stage: "geometry-shader", Fields: map[string]any{"ShaderPresent": shader != nil, "ShaderID": fmt.Sprintf("%p", shader)}, Error: err})
		}
		if err != nil {
			return err
		}
		skin, err := tree.GeometrySkin(item.Object)
		if rowObserve != nil {
			rowObserve(currentFlagDrawEvent{Stage: "geometry-skin", Fields: map[string]any{"SkinPresent": skin != nil, "SkinID": fmt.Sprintf("%p", skin)}, Error: err})
		}
		if err != nil {
			return err
		}
		key := currentUnitGeometry{flagRole: role, flagOwner: actor, view: item.View, source: item.Source, object: uint32(item.Object)}
		var texture cachedTexture
		triangles := 0
		if shader == nil && skin == nil && shape.Bones == 0 {
			data := shape.CurrentGeometryData()
			if data == nil {
				return errors.New("Flag rigid Geometry lost its actual Data owner")
			}
			allocation, err := data.StaticSourceAllocation()
			if err != nil {
				return err
			}
			value := *shape
			if data.Resident() == nil {
				value.Data = data.Value()
			}
			value.Positions, value.Normals = value.Data.Vertices, value.Data.Normals
			if len(value.Positions) != int(value.Data.VertexCount) {
				return &nap.UnsupportedCurrent{Operation: "Flag rigid draw lacks live POSITION or resident SOURCE allocation"}
			}
			var present bool
			triangles, present = currentRigidPrimitives(&value)
			if !present {
				return nil
			}
			key.allocation = allocation
			part = l.currentWorldFlagPart(pass, key)
			texture, err = l.bindCurrentFlagRigid(tree, pose, &value, part, draw.RenderClass, plotSize, shift, pass.previousDiffuse())
			if err != nil {
				return err
			}
		} else {
			program, err := l.selectWorldFlagProgram(pass, &key, shape, skin == nil, rowObserve)
			if err != nil {
				return err
			}
			if skin != nil {
				var hardware bool
				if rowObserve == nil {
					hardware, err = pose.CurrentSkinHardwareWithCapabilities(shape.Object, program.pool.currentSkinCapabilities, program)
				} else {
					hardware, err = currentFlagHardwareObserved(program, func(caps func() (nap.SkinRendererCapabilities, error), receiver nap.SkinShaderReceiver) (bool, error) {
						return pose.CurrentSkinHardwareWithCapabilities(shape.Object, caps, receiver)
					}, rowObserve)
				}
				if err != nil {
					return err
				}
				if hardware {
					return &nap.UnsupportedCurrent{Operation: "Flag named draw requires its reached hardware partition receiver"}
				}
				profile, err := program.pool.SkinCPUProjection()
				if err != nil {
					return err
				}
				started = l.window.assetStart()
				pose, err = tree.InstanceWithSkinCPUObject(item.View, item.Object, profile)
				l.window.unitDrawWork.ViewConstruct.record(started, 0, err != nil)
				if err != nil {
					return err
				}
				currentWorldFlagCamera(pose, camera)
				started = l.window.assetStart()
				err = pose.Apply(nil)
				l.window.unitDrawWork.ViewObserve.record(started, 0, err != nil)
				if err != nil {
					return err
				}
				if len(pose.Shapes) != 1 || pose.Shapes[0].Object != uint32(item.Object) {
					return errors.New("Flag software Skin changed its reached Geometry")
				}
				shape = &pose.Shapes[0]
				if len(shape.Positions) == 0 || len(shape.Data.TriangleIndices) == 0 {
					return nil
				}
			} else if shape.Data.VertexCount == 0 || shape.Data.TriangleCount == 0 {
				return nil
			}
			part = l.currentWorldFlagProgramPart(pass, key, program)
			if skin == nil {
				input := &packetFlagInputs{treeNamedRow{tree: tree, pose: pose, object: item.Object}, camera.CurrentShaderDrawCamera()}
				if err := l.bindCurrentFlagRigidProgram(input, shape, part, program, draw.RenderClass, shift, plotSize); err != nil {
					return err
				}
			} else {
				if err := l.bindCurrentFlagSoftwareGeometry(pose, shape, part, draw.RenderClass, plotSize, shift); err != nil {
					return err
				}
				if err := l.window.publishCurrentFlagMaterial(tree, pose, shape, part, program, nil, nil); err != nil {
					return err
				}
			}
			s := scene{w: l.window}
			if !part.visible {
				s.set(part.node, "set_visible", true)
				part.visible = s.err == nil
			}
			if rowObserve != nil {
				rowObserve(currentFlagDrawEvent{Stage: "part-visible", Fields: map[string]any{"Visible": part.visible, "NodePresent": part.node != nil}, Error: s.err})
			}
			if s.err != nil {
				return s.err
			}
			texture = program.texture
			triangles = len(shape.Data.TriangleIndices) / 3
		}
		completeCurrentWorldFlagPart(pass, role, shape, texture, triangles)
		return nil
	})
	if err != nil {
		failure := fmt.Errorf("WorldFlag%d: %w", draw.State.Serial, err)
		if hideFailed {
			return false, failure
		}
		return parentDrawFailure(pass, failure)
	}
	return true, nil
}

func (l *Land) appendCurrentWorldFlagPacketObserved(pass *currentUnitDrawPass, draw *presentation.WorldFlagCurrentDraw, current *presentation.WorldFlagCurrent, shift vec3, plotSize float32, observe currentFlagDrawObserver) (bool, error) {
	packet := draw.Packet
	for index := 0; index < packet.Len(); index++ {
		rigid, skin, named := packet.OrderedRow(index)
		generated := packet.GeneratedGeometryRow(index)
		selected := packet.NamedRigidRow(index)
		var item nap.CurrentDrawObject
		var drawErr, hideErr error
		switch {
		case selected == nil && generated != nil && rigid == nil && skin == nil && named == nil:
			item = generated.Occurrence()
			if item.View.Root != current.Outer || pass.target != nil {
				return false, errors.New("Flag text changed its outer map occurrence")
			}
			context := l.currentDrawContext(plotSize, shift)
			context.deferAlpha = pass.deferAlpha
			context.rigidPartial = &pass.report.PartialSource
			drawErr, hideErr = context.appendCurrentGeneratedGeometryRow(pass, generated, draw.RenderClass)
			if drawErr == nil {
				shape := generated.Shape()
				recordWorldFlagShape(pass, worldFlagCoin, &shape, int(shape.Data.TriangleCount))
			}
		case rigid != nil && skin == nil && named == nil && generated == nil && selected == nil:
			item = rigid.Occurrence()
			rowObserve := currentFlagRowObserver(observe, pass, item, index, "packet-rigid")
			if rowObserve != nil {
				rowObserve(currentFlagDrawEvent{Stage: "row-begin"})
			}
			drawErr, hideErr = l.appendCurrentWorldFlagRigidPacketRow(pass, draw, current, rigid, shift, plotSize)
			currentFlagObserveRowResult(rowObserve, nil, false, drawErr, hideErr, drawErr)
		case skin != nil && named == nil && rigid == nil && generated == nil && selected == nil:
			item = skin.Occurrence()
			if item.View.Root != current.Outer || item.View.Space != -1 || item.Source == "" {
				return false, errors.New("Flag Skin changed its outer occurrence")
			}
			role, _, err := currentWorldFlagPartRole(current, item.View)
			if err != nil {
				return false, err
			}
			drawErr = l.appendCurrentDefaultSkinPacketRow(pass, skin, item.View, item.Source, draw.RenderClass, false, shift, plotSize)
			if drawErr == nil {
				shape := skin.Shape()
				recordWorldFlagShape(pass, role, &shape, len(shape.Data.TriangleIndices)/3)
			}
		case (named != nil) != (selected != nil) && rigid == nil && skin == nil && generated == nil:
			var row worldFlagNamedObservation = named
			kind := "packet-named"
			if selected != nil {
				row, kind = selected, "packet-named-rigid"
			}
			item = row.Occurrence()
			rowObserve := currentFlagRowObserver(observe, pass, item, index, kind)
			if rowObserve != nil {
				rowObserve(currentFlagDrawEvent{Stage: "row-begin"})
			}
			drawErr, hideErr = l.appendCurrentWorldFlagNamedPacketRowObserved(pass, draw, current, row, shift, plotSize, rowObserve)
		default:
			return false, fmt.Errorf("WorldFlag%d packet row%d reached an unqualified physical family", draw.State.Serial, index)
		}
		if hideErr != nil {
			return false, fmt.Errorf("WorldFlag%d: %w", draw.State.Serial, errors.Join(drawErr, hideErr))
		}
		if drawErr != nil {
			return currentWorldFlagPacketFailure(pass, draw.State.Serial, item, true, drawErr)
		}
	}
	if err := packet.TailError(); err != nil {
		item, known := packet.FailedOccurrence()
		return currentWorldFlagPacketFailure(pass, draw.State.Serial, item, known, err)
	}
	return true, nil
}

type worldFlagNamedObservation interface {
	currentImmutableOrdinaryBaseOperands
	currentFlagMaterialOperands
	GeometryShader() (*nap.CurrentGeometryShader, error)
	ImportIdentity() nap.CurrentImportIdentity
	Shape() nap.RestShape
}

func (l *Land) appendCurrentWorldFlagNamedPacketRowObserved(pass *currentUnitDrawPass, draw *presentation.WorldFlagCurrentDraw, current *presentation.WorldFlagCurrent, row worldFlagNamedObservation, shift vec3, plotSize float32, observe currentFlagDrawObserver) (drawErr, hideErr error) {
	var part *spatialPart
	if observe != nil {
		defer func() {
			currentFlagObserveRowResult(observe, part, true, drawErr, hideErr, drawErr)
		}()
	}
	deformed, _ := row.(*nap.CurrentNamedSkinDrawObservation)
	rigid, _ := row.(*nap.CurrentNamedRigidDrawObservation)
	if pass.figure == nil || pass.figure.current == nil || deformed == nil && rigid == nil {
		return errors.New("Flag packet row lacks its retained physical figure"), nil
	}
	err := row.GeometryBorrow().Admit()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "geometry-admit", Error: err})
	}
	if err != nil {
		return err, nil
	}
	item, shape := row.Occurrence(), row.Shape()
	if item.Particle || item.View.Root != current.Outer || item.View.Space != -1 {
		return errors.New("Flag packet lost its actual world-space outer occurrence"), nil
	}
	if item.Object < 0 || uint64(item.Object) != uint64(shape.Object) || item.Source == "" || row.ImportIdentity().IsNull() {
		return errors.New("Flag packet changed its frozen Geometry identity"), nil
	}
	role, actor, err := currentWorldFlagPartRole(current, item.View)
	if err != nil {
		return err, nil
	}
	shader, err := row.GeometryShader()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "geometry-shader", Fields: map[string]any{"ShaderPresent": shader != nil, "ShaderID": fmt.Sprintf("%p", shader)}, Error: err})
	}
	if err != nil {
		return err, nil
	}
	if shader == nil {
		return errors.New("Flag named packet lost its actual BC or B8 owner"), nil
	}
	hasSkin := deformed != nil && deformed.SkinInstance() != nil
	if observe != nil {
		fields := map[string]any{"SkinPresent": hasSkin}
		if deformed != nil {
			fields["SkinID"] = fmt.Sprintf("%p", deformed.SkinInstance())
		}
		observe(currentFlagDrawEvent{Stage: "geometry-skin", Fields: fields})
	}
	if deformed != nil && !hasSkin || rigid != nil && shape.Bones != 0 {
		return errors.New("Flag named packet changed its Skin owner"), nil
	}
	key := currentUnitGeometry{flagRole: role, flagOwner: actor, view: item.View, source: item.Source, object: shape.Object}
	program, err := l.selectWorldFlagProgram(pass, &key, &shape, rigid != nil, observe)
	if err != nil {
		return err, nil
	}
	data, err := row.DataBorrow()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "data-borrow", Error: err})
	}
	if err != nil {
		return err, nil
	}
	err = data.Admit()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "data-admit", Error: err})
	}
	if err != nil {
		return err, nil
	}
	if deformed != nil {
		var hardware bool
		if observe == nil {
			hardware, err = deformed.CurrentSkinHardwareWithCapabilities(program.pool.currentSkinCapabilities, program)
		} else {
			hardware, err = currentFlagHardwareObserved(program, deformed.CurrentSkinHardwareWithCapabilities, observe)
		}
		if err != nil {
			return err, nil
		}
		if hardware {
			return &nap.UnsupportedCurrent{Operation: "Flag named draw requires its reached hardware partition receiver"}, nil
		}
		profile, err := program.pool.SkinCPUProjection()
		if err != nil {
			return err, nil
		}
		skin, err := deformed.SkinRendererBorrow()
		if err != nil {
			return err, nil
		}
		if err := skin.Admit(); err != nil {
			return err, nil
		}
		shape, err = deformed.SoftwareShape(profile)
		if err != nil {
			return err, nil
		}
		if shape.Object != uint32(item.Object) {
			return errors.New("Flag software Skin changed its reached Geometry"), nil
		}
		if len(shape.Positions) == 0 || len(shape.Data.TriangleIndices) == 0 {
			return nil, nil
		}
	} else if shape.Data.VertexCount == 0 || shape.Data.TriangleCount == 0 {
		return nil, nil
	}
	part = l.currentWorldFlagProgramPart(pass, key, program)
	defer func() {
		if drawErr == nil {
			return
		}
		part.visible = false
		if part.node != nil {
			s := scene{w: l.window}
			s.set(part.node, "set_visible", false)
			hideErr = s.err
		}
	}()
	if rigid != nil {
		if draw.Packet == nil {
			return errors.New("Flag named rigid packet lost its camera"), nil
		}
		input := &packetFlagInputs{rigid, draw.Packet.Camera().CurrentShaderDrawCamera()}
		if err := l.bindCurrentFlagRigidProgram(input, &shape, part, program, draw.RenderClass, shift, plotSize); err != nil {
			return err, nil
		}
	} else {
		if err := l.bindCurrentFlagSoftwareGeometryOperands(deformed, &shape, part, draw.RenderClass, plotSize, shift); err != nil {
			return err, nil
		}
		if err := l.window.publishCurrentFlagMaterialOperands(deformed, nil, &shape, part, program, nil, nil); err != nil {
			return err, nil
		}
	}
	s := scene{w: l.window}
	if !part.visible {
		s.set(part.node, "set_visible", true)
		part.visible = s.err == nil
	}
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "part-visible", Fields: map[string]any{"Visible": part.visible, "NodePresent": part.node != nil}, Error: s.err})
	}
	if s.err != nil {
		return s.err, nil
	}
	completeCurrentWorldFlagPart(pass, role, &shape, program.texture, len(shape.Data.TriangleIndices)/3)
	return nil, nil
}

func (l *Land) appendCurrentWorldFlagRigidPacketRow(pass *currentUnitDrawPass, draw *presentation.WorldFlagCurrentDraw, current *presentation.WorldFlagCurrent, row *nap.CurrentRigidDrawObservation, shift vec3, plotSize float32) (drawErr, hideErr error) {
	if pass.figure == nil || pass.figure.current == nil || row == nil {
		return errors.New("Flag packet row lacks its retained physical figure"), nil
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err, nil
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err, nil
	}
	if err := borrow.Admit(); err != nil {
		return err, nil
	}
	item, shape := row.Occurrence(), row.Shape()
	if item.Particle || item.View.Root != current.Outer || item.View.Space != -1 {
		return errors.New("Flag packet lost its actual world-space outer occurrence"), nil
	}
	if item.Object < 0 || uint64(item.Object) != uint64(shape.Object) || item.Source == "" || row.ImportIdentity().IsNull() {
		return errors.New("Flag packet changed its frozen Geometry identity"), nil
	}
	role, actor, err := currentWorldFlagPartRole(current, item.View)
	if err != nil {
		return err, nil
	}
	data := shape.CurrentGeometryData()
	if data == nil {
		return errors.New("Flag rigid Geometry lost its actual Data owner"), nil
	}
	allocation, err := data.StaticSourceAllocation()
	if err != nil {
		return err, nil
	}

	if data.Resident() == nil {
		shape.Data = data.Value()
	}
	shape.Positions, shape.Normals = shape.Data.Vertices, shape.Data.Normals
	if len(shape.Positions) != int(shape.Data.VertexCount) {
		return &nap.UnsupportedCurrent{Operation: "Flag rigid draw lacks live POSITION or resident SOURCE allocation"}, nil
	}
	triangles, present := currentRigidPrimitives(&shape)
	if !present {
		return nil, nil
	}
	key := currentUnitGeometry{flagRole: role, flagOwner: actor, allocation: allocation, view: item.View, source: item.Source, object: shape.Object}
	part := l.currentWorldFlagPart(pass, key)
	defer func() {
		if drawErr == nil {
			return
		}
		part.visible = false
		if part.node != nil {
			s := scene{w: l.window}
			s.set(part.node, "set_visible", false)
			hideErr = s.err
		}
	}()
	texture, err := l.bindCurrentFlagRigidOperands(row, &shape, part, draw.RenderClass, plotSize, shift, pass.previousDiffuse())
	if err != nil {
		return err, nil
	}
	completeCurrentWorldFlagPart(pass, role, &shape, texture, triangles)
	return nil, nil
}

func currentWorldFlagPacketFailure(pass *currentUnitDrawPass, serial uint64, item nap.CurrentDrawObject, known bool, err error) (bool, error) {
	complete, drawErr := currentRigidPacketFailure(pass, err)
	failure := fmt.Errorf("WorldFlag%d: %w", serial, err)
	if known {
		failure = fmt.Errorf("WorldFlag%d %s object%d view%+v: %w", serial, item.Source, item.Object, item.View, err)
	}
	if drawErr != nil {
		return complete, failure
	}

	pass.report.Partial[len(pass.report.Partial)-1] = failure.Error()
	return complete, nil
}

func completeCurrentWorldFlagPart(pass *currentUnitDrawPass, role worldFlagPartRole, shape *nap.RestShape, texture cachedTexture, triangles int) {
	pass.completeBodyMaterial(shape)
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += triangles
	if texture.ref != nil {
		pass.report.Textures = append(pass.report.Textures, texture.info)
	}
	recordWorldFlagShape(pass, role, shape, triangles)
}

func recordWorldFlagShape(pass *currentUnitDrawPass, role worldFlagPartRole, shape *nap.RestShape, triangles int) {
	flag := pass.flag
	switch role {
	case worldFlagMain:
		flag.report.Main.Shapes++
		flag.report.Main.Triangles += triangles
	case worldFlagCoin:
		flag.report.CoinActor.Shapes++
	case worldFlagGlow:
		flag.report.Glow.Shapes++
		if shape.Material != nil {
			flag.report.Glow.Alpha = shape.Material.Alpha
		}
	}
}

func (l *Land) selectWorldFlagProgram(pass *currentUnitDrawPass, key *currentUnitGeometry, shape *nap.RestShape, rigid bool, observe currentFlagDrawObserver) (*currentUnitProgram, error) {
	key.partition = -1
	if rigid {
		data := shape.CurrentGeometryData()
		if data == nil || shape.Bones != 0 {
			return nil, errors.New("Flag named rigid lost its actual Geometry")
		}
		allocation, err := data.SourceAllocation()
		if err != nil {
			return nil, err
		}
		key.allocation = allocation
	}
	f := pass.figure
	var previous *currentUnitProgram
	if pass.reached < len(f.parts) && f.current.geometry[pass.reached] == *key {
		previous = f.parts[pass.reached].currentProgram
	}
	return l.window.selectCurrentFlagDrawProgramObserved(key.source, shape, previous, observe)
}

func (l *Land) currentWorldFlagProgramPart(pass *currentUnitDrawPass, key currentUnitGeometry, program *currentUnitProgram) *spatialPart {
	part := l.currentWorldFlagPart(pass, key)
	if part.currentProgram != program {
		l.releaseCurrentUnitPart(part)
		part.currentProgram = program
	}
	return part
}

func (l *Land) currentWorldFlagPart(pass *currentUnitDrawPass, key currentUnitGeometry) *spatialPart {
	f := pass.figure
	if pass.reached == len(f.parts) {
		f.parts = append(f.parts, spatialPart{})
		f.current.geometry = append(f.current.geometry, key)
	} else if f.current.geometry[pass.reached] != key {
		l.releaseCurrentUnitPart(&f.parts[pass.reached])
		f.current.geometry[pass.reached] = key
	}
	return &f.parts[pass.reached]
}
