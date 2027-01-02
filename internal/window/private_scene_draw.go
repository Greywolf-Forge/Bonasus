//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type PrivateSceneSubmission struct {
	Shapes, Triangles, Instances int
	ZeroPass                     []ZeroPassGeometry       `json:",omitempty"`
	Textures                     []SceneTexture           `json:",omitempty"`
	Particles                    []ParticleDrawReport     `json:",omitempty"`
	Descriptors                  []ShaderDescriptorResult `json:",omitempty"`
	Partial                      []string                 `json:",omitempty"`
}

func (p *GeometryResidency) DrawPrivateSceneTarget(token presentation.PrivateSceneTarget, draw presentation.PrivateSceneDraw) error {
	return p.drawPrivateSceneTarget(token, draw, nil)
}

func (p *GeometryResidency) ObservePrivateSceneTargetDraw(token presentation.PrivateSceneTarget, draw presentation.PrivateSceneDraw) (out PrivateSceneSubmission, err error) {
	err = p.drawPrivateSceneTarget(token, draw, &out)
	return out, err
}

func (p *GeometryResidency) ReadPrivateSceneImage(token presentation.PrivateSceneTarget) (*image.NRGBA, error) {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return nil, err
	}
	if !held.published || p.w.privateSceneScope != nil || held.colorInit != nil {
		return nil, errors.New("private image has no completed idle DRAW")
	}
	group, err := p.privateImageColorTarget(held, nil)
	if err != nil {
		return nil, err
	}
	raw, err := p.w.readRenderedImagePixels(group.image)
	if err != nil {
		return nil, err
	}
	return raw.rgba()
}

func (p *GeometryResidency) drawPrivateSceneTarget(token presentation.PrivateSceneTarget, draw presentation.PrivateSceneDraw, out *PrivateSceneSubmission) (err error) {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return err
	}
	if !held.ready || held.camera == 0 {
		return errors.New("PrivateScene DRAW reached an unfinished target constructor")
	}
	tree, root, cull, camera, world, light, err := draw.Observe()
	if err != nil {
		return err
	}
	w := p.w
	width, height := held.spec.Width, held.spec.Height
	if held.imageGroup != nil {
		width, height = held.spec.AllocationWidth, held.spec.AllocationHeight
	}
	packet, err := w.privateSceneSourceCameraPacket(camera, world, width, height)
	if err != nil {
		return err
	}
	if err := cull.CheckSourceCamera(camera, world); err != nil {
		return err
	}
	port, err := held.borrow.resolve(w)
	if err != nil {
		return err
	}
	if port != held.port {
		return errors.New("PrivateScene DRAW target was replaced")
	}
	context, err := w.currentObjectDrawContext(held.borrow)
	if err != nil {
		return err
	}
	context.privateCamera = &nap.CurrentShaderDrawCamera{Eye: world.Translation, Basis: world.Rotation, Frustum: camera.Frustum, PerspectiveKnown: true, Perspective: !camera.Orthographic}
	context.privateModel, err = draw.ModelInputs()
	if err != nil {
		return err
	}
	scope, err := p.beginPrivateSceneDraw(held)
	if err != nil {
		return err
	}
	held.published = false
	defer func() {
		defer func() {
			held.drawing = false
			w.privateSceneScope = nil
		}()
		if err != nil {
			err = errors.Join(err, w.hideCurrentFigure(&held.figure))

			if w.drawFailure == nil {
				w.drawFailure = err
			}
		}
	}()
	if held.imageGroup == nil {

		color := rgba{held.spec.Clear[0], held.spec.Clear[1], held.spec.Clear[2], held.spec.Clear[3]}
		if err := w.privateSceneNativeRawClear(port, true, color); err != nil {
			return err
		}
		enabled, observed, err := w.privateSceneNativeRawClearState(port)
		if err != nil {
			return err
		}
		if !enabled || !privateSceneSameRGBA(observed, color) {
			return errors.New("provider refused the reached PrivateScene late raw clear")
		}
	}
	accepted, err := w.privateSceneNativeCameraSet(held.camera, true, packet.rawView,
		packet.rawProjection, packet.orthographic, packet.pixelViewport)
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("provider refused the actual PrivateScene raw camera")
	}

	pass, err := w.beginCurrentFigure(&held.figure, scope.progress.Begun, UnitFigureReport{})
	if err != nil {
		return err
	}
	pass.canonicalSun = light
	var operations []currentSourceNativeOperation
	if held.imageGroup != nil {
		pass.sourceCapture = w.captureCurrentSourcePart
	}
	eye := nap.NIFVec3{X: world.Translation[0], Y: world.Translation[1], Z: world.Translation[2]}
	basis := nap.NIFMatrix3Raw(world.Rotation)
	drawObject := func(item nap.CurrentDrawObject, span nap.CurrentCullProjection) error {
		if !item.Particle && !item.LegacyParticle {
			if err := tree.PrepareCurrentPrivateTexturePublication(item.Object, p); err != nil {
				return err
			}
		}
		if held.imageGroup != nil && !item.Particle && !item.LegacyParticle &&
			item.View.Import == -1 && item.View.Space == -1 && item.Source == "" {
			row, err := tree.CaptureCurrentGeneratedGeometryDraw(item, eye, basis)
			if err != nil {
				return err
			}
			drawErr, hideErr := context.appendCurrentGeneratedGeometryRow(&pass, row, 0)
			return errors.Join(drawErr, hideErr)
		}
		return context.appendCurrentOrdinaryGeometryObjectSpan(&pass, tree, item, span, 0, eye, basis)
	}
	render := func(item nap.CurrentDrawObject, span nap.CurrentCullProjection) error {

		first := pass.reached
		if err := w.isolateRefusedShape(item, drawObject(item, span)); err != nil {
			return err
		}
		if held.imageGroup != nil {

			op := currentSourceNativeOperation{occurrence: uint64(len(operations))}
			if err := w.appendCurrentSourceParts(&op, &pass, first); err != nil {
				return err
			}
			operations = append(operations, op)
		}
		return nil
	}
	if held.imageGroup != nil {
		err = p.consumePrivateSceneAlpha(held, draw, render)
	} else {
		err = currentCullRows(tree, root, -1, cull, render)
	}
	if err != nil {
		return err
	}
	for index := range held.figure.parts {
		part := &held.figure.parts[index]
		if part.node != nil {
			if err := w.commitSpatialPartTarget(part); err != nil {
				return err
			}
		}
	}
	w.endCurrentFigure(&pass, true)

	var before, after privateSceneNativeFrame
	var drawErr error
	if held.imageGroup != nil {
		if err := w.publishPrivateImageGroupSequence(held.imageGroup.native, operations); err != nil {
			return err
		}
		state, observeErr := w.privateImageGroupObserve(held.imageGroup.native)
		if observeErr != nil {
			return observeErr
		}
		if !state.selected || state.normalMode != 7 {
			return errors.New("PrivateScene DRAW lost actual group begin7")
		}
		before = state.frame
		after, drawErr = w.privateImageGroupDraw(held.imageGroup.native, held.frameClear.rgba)
	} else {
		before, err = w.privateSceneNativeObserve(port)
		if err != nil {
			return err
		}
		after, drawErr = w.privateSceneNativeDraw(port)
	}
	held.lastFrame = after
	completed := w.completePrivateSceneDraw(scope, before, after)
	progress, progressErr := w.DrawProgress()
	if progressErr == nil {
		progressErr = w.observeSourceSceneCompletion(progress)
		if progress != scope.progress {
			progressErr = errors.Join(progressErr, errors.New("PrivateScene target DRAW advanced an outer Window frame"))
		}
	}
	if !completed {
		drawErr = errors.Join(drawErr, fmt.Errorf("PrivateScene target DRAW refused: epoch=%d status=%d reason=%d clear=%t scene=%t",
			after.Epoch, after.Status, after.Reason, after.RawSceneClearSubmitted, after.ScenePathCompleted))
	}
	if err = errors.Join(drawErr, progressErr); err != nil {
		return err
	}
	held.published = true
	if out != nil {
		r := pass.report
		out.Shapes, out.Triangles = r.Shapes, r.Triangles
		out.ZeroPass = slices.Clone(r.ZeroPass)
		for _, op := range operations {
			out.Instances += len(op.instances)
		}
		out.Textures = slices.Clone(r.Textures)
		for i := range out.Textures {
			out.Textures[i].Region = slices.Clone(out.Textures[i].Region)
		}
		out.Particles = slices.Clone(r.Particles)
		out.Descriptors = slices.Clone(r.ShaderDescriptorResults)
		out.Partial = slices.Clone(r.Partial)
	}
	return nil
}
