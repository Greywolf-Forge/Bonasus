//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func unitCurrentShaderDrawCamera(frame *presentation.WorldFrame) (out nap.CurrentShaderDrawCamera) {
	if frame == nil {
		return out
	}
	return frame.CurrentShaderDrawCamera()
}

func (sub *unitSubRuntime) snapshotShaderDrawRole(
	root int, call unitSubCall, projection nap.CurrentCullProjection,
	rigid func() []*nap.CurrentNamedRigidDrawObservation,
	capture ...func() ([]*nap.CurrentNamedSkinDrawObservation, *nap.CurrentShaderGlobalObservation, nap.CurrentRigidDrawClass, error),
) (*nap.CurrentTree, *nap.CurrentShaderParameterObservation, error) {
	camera := unitCurrentShaderDrawCamera(call.drawCamera)
	return sub.owner.tree.SnapshotUnitShaderDrawRole(root,
		func(request nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error) {
			return call.queries.host.graphicsAssets.ExecuteCurrentShaderDraw(request, camera)
		},
		func() (*nap.CurrentTree, error) {

			for i := 0; i < projection.Len(); i++ {
				item, err := projection.Row(i)
				if err != nil {
					return nil, err
				}
				tree := sub.owner.tree
				if item.Particle || item.LegacyParticle {
					tree.PrepareCurrentBaseTexturePublication(item.Object)
					if err := presentation.PrepareUnitParticleTexture(tree, item); err != nil {
						return nil, err
					}
				} else {
					tree.PrepareCurrentUnitTexturePublication(item.Object)
				}
			}
			return presentation.CloneCurrentTree(sub.owner.tree, new(nap.InlineTimeCache), call.queries.host.particleProcess)
		}, rigid, capture...)
}

func (sub *unitSubRuntime) captureParticleRole(
	root int, shadow bool, call unitSubCall, projection nap.CurrentCullProjection,
	spans []nap.CurrentCullProjection, bindingFor func(nap.CurrentCullProjection) (unitCullBinding, error),
) (*nap.CurrentTree, *nap.CurrentShaderParameterObservation, error) {
	var rigid []*nap.CurrentNamedRigidDrawObservation
	views := make([]presentation.UnitCurrentView, 0, len(spans))
	tree, parameters, err := sub.snapshotShaderDrawRole(root, call, projection,
		func() []*nap.CurrentNamedRigidDrawObservation { return rigid },
		func() ([]*nap.CurrentNamedSkinDrawObservation, *nap.CurrentShaderGlobalObservation, nap.CurrentRigidDrawClass, error) {
			var skins []*nap.CurrentNamedSkinDrawObservation
			for _, span := range spans {
				binding, err := bindingFor(span)
				if err != nil {
					return nil, nil, 0, err
				}
				packet, family, err := presentation.CaptureUnitShaderSpan(binding.imported.origin, root, binding.source, *call.drawCamera, span)
				if err != nil || family != 0 {
					return nil, nil, family, err
				}
				for i := 0; i < packet.Len(); i++ {
					if _, _, named := packet.OrderedRow(i); named != nil {
						skins = append(skins, named)
					}
					if row := packet.NamedRigidRow(i); row != nil {
						rigid = append(rigid, row)
					}
				}
				views = append(views, presentation.UnitCurrentView{
					Packet: packet, Cull: span, View: packet.RootView(), Source: binding.source,
					AssetRef: binding.imported.reference, Shadow: shadow,
				})
				if packet.TailError() != nil {
					break
				}
			}
			globals, err := call.queries.host.graphicsAssets.CaptureCurrentShaderGlobals(sub.owner.tree)
			return skins, globals, 0, err
		})
	if err != nil || tree != nil {
		return tree, parameters, err
	}
	if err := sub.owner.tree.CompleteCullPacket(projection); err != nil {
		return nil, nil, err
	}
	sub.drawViews = append(sub.drawViews, views...)
	return nil, nil, nil
}
