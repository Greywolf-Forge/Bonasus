// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type UnitParentRenderPacket struct {
	root, geometry int
	camera         WorldFrame
	observation    *nap.CurrentGeneratedColorDrawObservation
}

func (p *UnitParentRenderPacket) Root() int          { return p.root }
func (p *UnitParentRenderPacket) Geometry() int      { return p.geometry }
func (p *UnitParentRenderPacket) Camera() WorldFrame { return p.camera }
func (p *UnitParentRenderPacket) Observation() *nap.CurrentGeneratedColorDrawObservation {
	return p.observation
}

func CapturePreparedUnitParentRenderPacket(tree *nap.CurrentTree, root, geometry int, camera WorldFrame) (*UnitParentRenderPacket, error) {
	if tree == nil || root < 0 || geometry < 0 || root == geometry {
		return nil, errors.New("Parent packet lacks its reached physical root/health geometry")
	}
	packet := &UnitParentRenderPacket{root: root, geometry: geometry, camera: camera}
	if !tree.VisibleFrom(root, geometry) {
		return packet, nil
	}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	observation, err := tree.CaptureCurrentGeneratedColorDraw(root, geometry, eye, basis)
	if err != nil {
		return nil, err
	}
	packet.observation = observation
	return packet, nil
}
