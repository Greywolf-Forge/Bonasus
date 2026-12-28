// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentSkinResidencyEntry struct {
	Resident GeometryResident
	Stream   uint32
}

type SkinGeometryResidencyBackend interface {
	CurrentSkinCapabilities() (SkinRendererCapabilities, error)
	QueueSkinGeometry(data *CurrentGeometryData, partition CurrentSkinPartitionView, declaration *CurrentShaderDeclaration) ([]CurrentSkinResidencyEntry, error)
}

func (i *CurrentImport) resideSkinGeometry(object int, backend GeometryResidencyBackend, users *geometryUsers) error {
	tree := i.tree
	node := tree.nodes[object]
	data := node.shape.currentData
	hardware, err := tree.currentSkinHardwareWithCapabilities(object, func() (SkinRendererCapabilities, error) {
		receiver, ok := backend.(interface {
			CurrentSkinCapabilities() (SkinRendererCapabilities, error)
		})
		if !ok {
			return SkinRendererCapabilities{}, unsupportedCurrent("cold SOURCE Skin requires its actual renderer capability receiver")
		}
		return receiver.CurrentSkinCapabilities()
	}, nil)
	if err != nil {
		return err
	}
	if !hardware {

		data.maskConsistency(0x0fff, 0x8000)
		return backend.FlushGeometry()
	}
	if data.private || data.source == nil {
		return unsupportedCurrent("cold SOURCE Skin residency requires immutable source streams")
	}

	shader, err := tree.currentSkinShaderReceiver(node.shader)
	if err != nil {
		return err
	}
	if shader == nil {
		return unsupportedCurrent("cold SOURCE Skin has no actual BC vertex declaration receiver")
	}
	value, err := shader.VertexDeclaration()
	if err != nil {
		return err
	}
	declaration, ok := value.(*CurrentShaderDeclaration)
	if !ok || declaration == nil {
		return unsupportedCurrent("cold SOURCE Skin requires its actual physical vertex declaration")
	}
	partition, err := tree.SkinPartition(node.skin)
	if err != nil {
		return err
	}
	receiver, ok := backend.(SkinGeometryResidencyBackend)
	if !ok {
		return unsupportedCurrent("cold SOURCE Skin requires its actual Partition queue receiver")
	}
	entries, err := receiver.QueueSkinGeometry(data, partition, declaration)
	if err != nil {

		return err
	}
	if err := backend.FlushGeometry(); err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.Resident == nil || !entry.Resident.GeometryReady() {
			return errors.New("cold SOURCE Skin renderer queue has not completed")
		}
	}
	for _, entry := range entries {
		if entry.Stream != 0 {
			continue
		}
		var weights *currentSkinData
		if data.value.KeepFlags&0x20 == 0 {
			state := tree.skins[node.skin]
			if state == nil || state.data == nil {
				return unsupportedCurrent("cold SOURCE Skin completion reached NULL SkinData")
			}
			weights = state.data
		}
		users.completeSkin(data, weights)
		break
	}
	return nil
}

func (u *geometryUsers) completeSkin(d *CurrentGeometryData, weights *currentSkinData) {
	if u.meshes[d].software || !d.acknowledgeStaticGeometryConsistency() {
		return
	}
	d.releaseGeometryCPU(false)
	if weights == nil || weights.weightsFreed {
		return
	}
	for _, mesh := range u.weights[weights] {
		if mesh == nil || u.meshes[mesh].software || mesh.consistency()&0xf000 == 0x8000 || mesh.value.KeepFlags&0x20 != 0 {
			return
		}
	}
	weights.releaseWeightPointers()
}

func (d *currentSkinData) releaseWeightPointers() {
	d.drawHeader = nil
	for j := range d.value.Bones {
		if j < len(d.boneStates) && d.boneStates[j].weights != nil {
			d.boneStates[j].weights.freed = true
			d.boneStates[j].weights = nil
		}
		d.value.Bones[j].Weights = nil
	}
	d.weightsFreed = true
}
