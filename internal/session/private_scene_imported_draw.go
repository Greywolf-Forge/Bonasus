//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

func drawImportedPrivateSceneTarget(renderer presentation.PrivateSceneRenderer,
	target presentation.PrivateSceneTarget, rootRef nap.CurrentAVReference,
	camera nap.CurrentCameraReference) error {
	frame, ok := renderer.(presentation.PrivateSceneTargetFrameRenderer)
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "imported private target actual frame/accumulator receiver is unbound"}
	}
	return frame.WithPrivateSceneTargetFrame(target, func(captured nap.CurrentAlphaAccumulatorReference, captureKnown bool) error {
		if !captureKnown {
			return errors.New("imported private target frame has no actual installed accumulator capture")
		}

		tree, root, err := rootRef.Resolve()
		if err != nil {
			return err
		}
		state, err := camera.State()
		if err != nil {
			return err
		}
		world, err := camera.World()
		if err != nil {
			return err
		}
		update := func(object int, at float32, controllers bool) error {
			return tree.Update(object, nap.CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
		}

		return tree.WithOrdinaryCull(root, nap.SourceCurrentCullCamera(state, world, 0, false), update, func(pass *nap.CurrentCullPass) error {
			if !captured.IsNull() {
				if err := captured.Begin(camera); err != nil {
					return err
				}
			}
			return presentation.WithPrivateSceneDraw(tree, root, pass, captured, captureKnown, state, world, nap.CurrentEffectProvenance{}, func(draw presentation.PrivateSceneDraw) error {
				return renderer.DrawPrivateSceneTarget(target, draw)
			})
		})
	})
}
