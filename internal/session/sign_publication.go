//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (h *services) drawMapSign(
	p gamecore.Provider, record *mapSignRecord,
	camera presentation.WorldFrame, cameras []presentation.WorldFrame,
	publish func(*presentation.OrdinaryEffectDraw) error,
) error {
	if err := Check(p); err != nil {
		return err
	}
	return record.drawPhysical(camera, cameras, func(tree *nap.CurrentTree, root int, class, key int32, flag bool, sameCamera presentation.WorldFrame) error {
		if publish == nil {
			return &nap.UnsupportedCurrent{Operation: "map sign: draw packet consumer is unavailable"}
		}
		if record.query.host != h || record.physical.model.tree != tree {
			return errors.New("Sign DRAW lost its actual application/model namespace")
		}
		rootRef := record.physical.model.owner.Borrow()
		ownerTree, ownerRoot, err := rootRef.Resolve()
		if err != nil {
			return err
		}
		if ownerTree != tree || ownerRoot != root {
			return errors.New("Sign DRAW changed its common owning root")
		}
		identity := presentation.GeneratedModelRootIdentity{
			Namespace: presentation.GeneratedModelMapSign,
			Session:   record.ref.Session, Generation: record.ref.Generation,
			Serial: record.ref.Serial, Root: root,
		}
		model := func(child int, at float32, controllers bool) error {
			return tree.Update(child, nap.CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
		}
		return tree.WithOrdinaryCull(root, nap.OrdinaryCurrentCullCamera(sameCamera.CurrentShaderDrawCamera()), model, func(pass *nap.CurrentCullPass) error {
			projection, err := pass.Projection()
			if err != nil {
				return err
			}
			if projection.Len() == 0 {
				return nil
			}
			draw, err := presentation.CaptureCulledOrdinaryGeneratedRenderPacketWithShaderRole(
				rootRef, identity, class, key, flag, sameCamera, projection,
				func(request nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error) {
					return h.graphicsAssets.ExecuteCurrentShaderDraw(request, sameCamera.CurrentShaderDrawCamera())
				})
			if err != nil {
				return err
			}
			return publish(draw)
		})
	})
}

func (h *services) publishMapSign(p gamecore.Provider, sign *mapSignRecord, index int, views []presentation.WorldFrame, emit func(presentation.UnitCurrentDrawSegment)) error {
	return h.drawMapSign(p, sign, views[index], views, func(draw *presentation.OrdinaryEffectDraw) error {
		emit(presentation.UnitCurrentDrawSegment{Effect: draw, ViewIndex: index, SourceKey: draw.SourceKey})
		return nil
	})
}
