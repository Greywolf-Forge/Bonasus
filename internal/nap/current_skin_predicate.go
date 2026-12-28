// SPDX-License-Identifier: MIT
package nap

import "errors"

type SkinRendererCapabilities struct {
	FixedFunction         bool
	VertexShaderAvailable bool
	MixedVertexProcessing bool
}

type SkinShaderReceiver interface {
	AllPassesHaveVertexShader() (bool, error)
	VertexDeclaration() (SkinVertexDeclarationReceiver, error)
}

type SkinVertexDeclarationReceiver interface {
	SoftwareVertexProcessingRequested() (bool, error)
}

func SkinHardwareCapability(caps SkinRendererCapabilities, cast func() (SkinShaderReceiver, error)) (bool, error) {
	if caps.FixedFunction {
		return true, nil
	}
	if cast == nil {
		return false, errors.New("Skin capability lacks its actual Geometry shader RTTI receiver")
	}
	shader, err := cast()
	if err != nil || shader == nil {
		return false, err
	}
	if caps.VertexShaderAvailable {
		yes, err := shader.AllPassesHaveVertexShader()
		if err != nil || yes {
			return yes, err
		}
	}
	if caps.MixedVertexProcessing {
		declaration, err := shader.VertexDeclaration()
		if err != nil || declaration == nil {
			return false, err
		}

		declaration, err = shader.VertexDeclaration()
		if err != nil {
			return false, err
		}
		if declaration == nil {
			return false, errors.New("Skin vertex declaration became NULL before its reached virtual+58")
		}
		return declaration.SoftwareVertexProcessingRequested()
	}
	return false, nil
}

type currentSkinPartitionDrawObservation struct {
	present   bool
	blocks    int
	resources *currentSkinPartitionResources
}

func currentSkinPartitionForDraw(handle *CurrentSkinInstance, state *currentSkinState) (currentSkinPartitionDrawObservation, error) {
	if handle == nil {
		return currentSkinPartitionDrawObservation{}, nil
	}
	if state == nil {
		return currentSkinPartitionDrawObservation{}, errors.New("Skin draw predicate lost its actual B8 bank entry")
	}
	if state.partition == nil {
		return currentSkinPartitionDrawObservation{}, nil
	}
	return currentSkinPartitionDrawObservation{present: true,
		blocks: len(state.partition.value.Partitions), resources: state.partition.resources}, nil
}

func (s *CurrentTree) skinHardwareQuery(object int, data *CurrentGeometryData, query func() (bool, error)) (bool, error) {
	return currentSkinHardwareQuery(data, func() (currentSkinPartitionDrawObservation, error) {
		node := s.nodes[object]
		return currentSkinPartitionForDraw(node.skin, s.skins[node.skin])
	}, query)
}

func currentSkinHardwareQuery(data *CurrentGeometryData, partition func() (currentSkinPartitionDrawObservation, error), query func() (bool, error)) (bool, error) {
	var resident GeometryResident
	if data.current != nil || data.rendererSource != nil {

		borrow, err := data.DrawBorrow()
		if err != nil {
			return false, err
		}
		resident, err = borrow.RendererData()
		if err != nil {
			return false, err
		}
	} else {
		resident = data.Resident()
	}
	if resident != nil {
		return false, nil
	}
	selected, err := partition()
	if err != nil || !selected.present {
		return false, err
	}

	if selected.blocks == 0 {
		return false, unsupportedCurrent("hardware skinning requires a first partition block")
	}

	if selected.resources != nil && len(selected.resources.blocks) != 0 && selected.resources.blocks[0] != nil {
		return true, nil
	}
	return query()
}

func (p *Pose) CurrentSkinHardware(object uint32, caps SkinRendererCapabilities, program SkinShaderReceiver) (bool, error) {
	return p.CurrentSkinHardwareWithCapabilities(object, func() (SkinRendererCapabilities, error) { return caps, nil }, program)
}

func (p *Pose) CurrentSkinHardwareWithCapabilities(object uint32, capabilities func() (SkinRendererCapabilities, error), program SkinShaderReceiver) (bool, error) {
	if p == nil || p.current == nil || !p.current.tree.valid(int(object)) {
		return false, errors.New("Skin draw capability requires a CURRENT Geometry")
	}
	return p.current.tree.currentSkinHardwareWithCapabilities(int(object), capabilities, program)
}

func (tree *CurrentTree) currentSkinHardwareWithCapabilities(object int, capabilities func() (SkinRendererCapabilities, error), program SkinShaderReceiver) (bool, error) {
	node := tree.nodes[object]
	if node.shape == nil || node.shape.currentData == nil {
		return false, errors.New("Skin draw capability lacks physical GeometryData")
	}
	return tree.skinHardwareQuery(int(object), node.shape.currentData, func() (bool, error) {
		if capabilities == nil {
			return false, errors.New("Skin draw lacks its actual renderer capability receiver")
		}
		caps, err := capabilities()
		if err != nil {
			return false, err
		}
		return SkinHardwareCapability(caps, func() (SkinShaderReceiver, error) {
			if program != nil {
				return program, nil
			}
			return tree.currentSkinShaderReceiver(node.shader)
		})
	})
}
