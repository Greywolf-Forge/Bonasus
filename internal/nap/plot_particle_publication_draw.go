// SPDX-License-Identifier: MIT
package nap

type plotParticleDrawBinding struct {
	data     CurrentParticleDataDrawBorrow
	capacity uint16
}

type plotParticleDrawRuntime interface {
	CapturePlotParticleStreams(*CurrentTree, CurrentDrawObject, CurrentParticleDataDrawBorrow) (CurrentParticleDrawStreams, error)
}

func (p *CurrentPlotExecution) capturePlotParticleDraw(tree *CurrentTree, item CurrentDrawObject, node *plotCurrentAV,
	proof *plotGeometryDrawBinding) (*CurrentParticleDrawObservation, error) {
	bank := proof.particle
	runtime, ok := node.origin.Runtime().(plotParticleDrawRuntime)
	if !ok || item.View.Space != -1 || item.View.Root != tree.Root() ||
		item.View.Import < 0 || item.View.Import >= len(tree.imports) || tree.imports[item.View.Import] != node.origin {
		return nil, unsupportedCurrent("Plot particle DRAW lacks its reached Parent System runtime")
	}
	streams, err := runtime.CapturePlotParticleStreams(tree, item, bank.data)
	if err != nil {
		return nil, err
	}
	streams.Capacity = bank.capacity
	out := &CurrentParticleDrawObservation{
		draw:    currentDrawObservation{occurrence: item, importID: proof.identity, geometry: proof.geometry},
		streams: streams, data: bank.data, system: int32(node.source),
	}
	tree.captureParticleDrawOperands(out, func(memo *currentPropertyObservationMemo) (RestShape, error) {
		shape, err := tree.SurfaceForParticleDrawObject(item.View, item.Object)
		if err != nil {
			return shape, err
		}

		if shape.Texturing != nil && len(shape.Texturing.Textures) != 0 {
			base := shape.Texturing.Textures[0]
			if base.Enabled && base.HasTransform {
				if err := p.PrepareDrawTexture(tree, item.View, item.Object, 0); err != nil {
					return RestShape{}, err
				}
			}
		}
		return freezePlotExecutionDrawShape(shape, node, tree, memo)
	})
	return out, nil
}
