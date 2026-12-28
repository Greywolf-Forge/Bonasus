// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type UnitGeneratedTexturedRenderPacket struct {
	root, object int
	camera       WorldFrame
	observation  *nap.CurrentGeneratedTexturedDrawObservation
}

func (p *UnitGeneratedTexturedRenderPacket) Root() int          { return p.root }
func (p *UnitGeneratedTexturedRenderPacket) Object() int        { return p.object }
func (p *UnitGeneratedTexturedRenderPacket) Camera() WorldFrame { return p.camera }
func (p *UnitGeneratedTexturedRenderPacket) Observation() *nap.CurrentGeneratedTexturedDrawObservation {
	return p.observation
}

func CapturePreparedUnitGeneratedTexturedRenderPacket(tree *nap.CurrentTree, root, object int, camera WorldFrame) (*UnitGeneratedTexturedRenderPacket, error) {
	if tree == nil || root < 0 || object < 0 {
		return nil, errors.New("generated packet lacks its reached physical root/Geometry")
	}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	tree.PrepareCurrentBaseTexturePublication(object)
	observation, err := tree.CaptureCurrentGeneratedTexturedDraw(root, object, eye, basis)
	if err != nil {
		return nil, err
	}
	return &UnitGeneratedTexturedRenderPacket{
		root: root, object: object, camera: camera, observation: observation,
	}, nil
}

func (v UnitCurrentView) ValidateGeneratedProjection() error {
	generated := v.Generated
	if generated == nil || generated.Root < 0 || generated.Object < 0 ||
		v.Packet != nil || v.ShaderParameters != nil || v.ShaderGlobals != nil ||
		v.View != (nap.CurrentView{}) {
		return errors.New("generated role changed its exclusive physical occurrence")
	}
	packet := generated.Packet
	if packet == nil {
		if v.Tree == nil {
			return errors.New("generated role lacks its immutable projection")
		}
		return nil
	}
	if v.Tree != nil || packet.Root() != generated.Root || packet.Object() != generated.Object ||
		packet.Observation() == nil {
		return errors.New("generated packet changed its sealed physical occurrence")
	}
	return nil
}
