// SPDX-License-Identifier: MIT
package nap

type CurrentPlotSourceDrawObservation struct {
	class     CurrentRigidDrawClass
	rigid     *CurrentRigidDrawObservation
	skinCPU   *CurrentSkinCPUDrawObservation
	namedSkin *CurrentNamedSkinDrawObservation
	particle  *CurrentParticleDrawObservation
	legacy    *CurrentLegacyParticleDrawObservation
}

func (o *CurrentPlotSourceDrawObservation) LegacyParticle() *CurrentLegacyParticleDrawObservation {
	if o == nil {
		return nil
	}
	return o.legacy
}

func (o *CurrentPlotSourceDrawObservation) Particle() *CurrentParticleDrawObservation {
	if o == nil {
		return nil
	}
	return o.particle
}

func (o *CurrentPlotSourceDrawObservation) Class() CurrentRigidDrawClass {
	if o == nil {
		return 0
	}
	return o.class
}
func (o *CurrentPlotSourceDrawObservation) Rigid() *CurrentRigidDrawObservation {
	if o == nil {
		return nil
	}
	return o.rigid
}
func (o *CurrentPlotSourceDrawObservation) SkinCPU() *CurrentSkinCPUDrawObservation {
	if o == nil {
		return nil
	}
	return o.skinCPU
}
func (o *CurrentPlotSourceDrawObservation) NamedSkin() *CurrentNamedSkinDrawObservation {
	if o == nil {
		return nil
	}
	return o.namedSkin
}

type plotSkinDrawBinding struct {
	identity  *CurrentSkinInstance
	skin      CurrentSkinRendererBorrow
	data      *currentSkinLifetime
	partition *currentSkinLifetime
}

func capturePlotSkinDrawBinding(sourceTree, targetTree *CurrentTree, source, copy *plotCurrentAV) (*plotSkinDrawBinding, error) {
	state := source.geometry.skin
	if source.geometry.skinPendingRetain {
		return nil, unsupportedCurrent("Plot SOURCE Skin publication reached pending B8 ownership")
	}
	if source.skin == nil || state == nil || state.identity != source.skin || sourceTree.skins[source.skin] != state {
		return nil, unsupportedCurrent("Plot SOURCE Skin publication lost its actual B8 alias/bank")
	}
	if state.current == nil || state.current.snapshot || state.current.kind != "NiSkinInstance" {
		return nil, unsupportedCurrent("Plot SOURCE Skin publication lacks its physical Skin constructor")
	}
	out := &plotSkinDrawBinding{identity: source.skin, skin: currentSkinRendererBorrow(state.current)}
	if state.data != nil {
		if state.data.current == nil || state.data.current.snapshot || state.data.current.kind != "NiSkinData" {
			return nil, unsupportedCurrent("Plot SOURCE Skin publication lacks its physical SkinData constructor")
		}
		out.data = state.data.current
	}
	if state.partition != nil {
		if state.partition.current == nil || state.partition.current.snapshot || state.partition.current.kind != "NiSkinPartition" {
			return nil, unsupportedCurrent("Plot SOURCE Skin publication lacks its physical Partition constructor")
		}
		out.partition = state.partition.current
	}
	frozen := targetTree.skins[copy.skin]
	if copy.skin != source.skin || !out.matches(frozen) || frozen.cache != state.cache {
		return nil, unsupportedCurrent("Plot SOURCE Skin publication changed its detached Skin/Data/Partition correspondence")
	}
	return out, nil
}

func (b *plotSkinDrawBinding) matches(state *currentSkinState) bool {
	if b == nil || state == nil || state.identity != b.identity || state.current == nil || !state.current.snapshot ||
		!currentSkinRendererBorrow(state.current).SameOwner(b.skin) {
		return false
	}
	if (state.data == nil) != (b.data == nil) || (state.partition == nil) != (b.partition == nil) {
		return false
	}
	if state.data != nil && (state.data.current == nil || !state.data.current.snapshot ||
		state.data.current.physicalOwner() != b.data) {
		return false
	}
	if state.partition != nil && (state.partition.current == nil || !state.partition.current.snapshot ||
		state.partition.current.physicalOwner() != b.partition) {
		return false
	}
	return true
}

func (b *plotSkinDrawBinding) matchesExecution(publication, execution *CurrentTree, original, node *plotCurrentAV) bool {
	return node.skin == b.identity && original.skin == b.identity &&
		b.matches(execution.skins[node.skin]) && b.matches(publication.skins[original.skin]) &&
		execution.skins[node.skin].cache == publication.skins[original.skin].cache
}

func (p *CurrentPlotExecution) CapturePlotSourceDraw(publication *PlotMetadata, tree *CurrentTree,
	item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentPlotSourceDrawObservation, error) {
	return p.CapturePlotSourceDrawWithReader(publication, tree, item, eye, basis, nil)
}

func (p *CurrentPlotExecution) CapturePlotSourceDrawWithReader(publication *PlotMetadata, tree *CurrentTree,
	item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw, reader func(*RestShape) (int, error)) (*CurrentPlotSourceDrawObservation, error) {
	if item.LegacyParticle {
		row, err := p.CapturePlotLegacyParticleDraw(publication, tree, item)
		if err != nil {
			return nil, err
		}
		return &CurrentPlotSourceDrawObservation{class: CurrentRigidDrawLegacyParticles, legacy: row}, nil
	}
	node, data, proof, err := p.capturePlotSourceDrawHeader(publication, tree, item, 0)
	if err != nil {
		return nil, err
	}
	if proof.family == CurrentRigidDrawParticles {
		row, err := p.capturePlotParticleDraw(tree, item, node, proof)
		if err != nil {
			return nil, err
		}
		return &CurrentPlotSourceDrawObservation{class: proof.family, particle: row}, nil
	}
	var prepare func(*RestShape) (bool, error)
	if reader != nil && (proof.family == CurrentRigidDrawSource || proof.family == CurrentRigidDrawSkin || proof.family == CurrentRigidDrawNamed) {
		prepare = func(shape *RestShape) (bool, error) {
			slot, e := reader(shape)
			if e != nil || slot < 0 {
				return false, e
			}
			return true, p.PrepareDrawTexture(tree, item.View, item.Object, slot)
		}
	}
	row, err := capturePlotPreparedObservation(tree, item, node, data, proof, eye, basis, prepare)
	if err != nil {
		return nil, err
	}
	out := &CurrentPlotSourceDrawObservation{class: proof.family}
	switch proof.family {
	case CurrentRigidDrawSource:
		out.rigid = &CurrentRigidDrawObservation{currentDrawObservation: row}
	case CurrentRigidDrawDefaultSkin, CurrentRigidDrawSkin, CurrentRigidDrawNamed:

		shader, shaderErr := tree.GeometryShader(item.Object)
		family := currentDrawFamilyCapture{skin: proof.skin != nil, named: proof.family != CurrentRigidDrawDefaultSkin,
			shader: shader, shaderErr: shaderErr, shapeShader: node.shape.currentShader,
			shapeShaderState: node.shape.currentShaderState}
		if family.named {
			out.namedSkin = tree.captureNamedSkinDrawObservation(row, item, &family)
		} else {
			out.skinCPU = tree.captureSkinCPUDrawObservation(row, item, &family)
		}
	default:
		return nil, unsupportedCurrent("Plot SOURCE DRAW has no qualified physical family")
	}
	return out, nil
}
