// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleMeshActiveFrame struct {
	capturedData nap.CurrentParticleDataReference
	cursor       uint32
	index        uint16
	phase        string
	child        nap.CurrentAVReference
	angles       []float32
	axes         []nap.NIFVec3
	descriptions []nap.NIFParticleDescription
}

type particleMeshActivePrefixError struct {
	cause error
	frame *particleMeshActiveFrame
}

func (e *particleMeshActivePrefixError) Error() string {
	return fmt.Sprintf("NiPSysMeshUpdateModifier %s particle%d: %v", e.frame.phase, e.frame.index, e.cause)
}
func (e *particleMeshActivePrefixError) Unwrap() error { return e.cause }

func (e *ParticleInstance) updateCurrentMeshUpdate(_ int32, capturedData nap.CurrentParticleDataReference, _ float32) (returned error) {
	frame := &particleMeshActiveFrame{capturedData: capturedData, phase: "mesh update get data"}
	defer func() {
		if returned != nil {
			returned = &particleMeshActivePrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := borrowCurrentParticleData(capturedData)
	if err != nil {
		return err
	}
	frame.angles = data.Angles
	frame.phase = "mesh update load axes"
	frame.axes = data.Axes
	frame.phase = "mesh update active count"
	if data.Active == 0 {
		return nil
	}
	for {
		frame.index = uint16(frame.cursor)
		frame.phase = "mesh update refresh data"
		data, err = borrowCurrentParticleData(capturedData)
		if err != nil {
			return err
		}

		frame.descriptions = data.Descriptions
		frame.phase = "mesh update get node"
		if data.mesh == nil || capturedData.Type() != "NiMeshPSysData" {
			return errors.New("reached Data+68 lacks MeshData storage")
		}
		node := data.mesh.node.Borrow()
		frame.phase = "mesh update get child"
		frame.child, err = node.BorrowMeshUpdateChild(frame.index)
		if err != nil {
			return err
		}
		positions := data.Positions
		frame.phase = "mesh update read position"
		if int(frame.index) >= len(positions) {
			return errors.New("Position.X lacks reached storage")
		}
		x := positions[frame.index].X
		frame.phase = "mesh update write x"
		if err := frame.child.StoreMeshUpdateLocalTranslation(0, x); err != nil {
			return err
		}
		y := positions[frame.index].Y
		frame.phase = "mesh update write y"
		if err := frame.child.StoreMeshUpdateLocalTranslation(1, y); err != nil {
			return err
		}
		z := positions[frame.index].Z
		frame.phase = "mesh update write z"
		if err := frame.child.StoreMeshUpdateLocalTranslation(2, z); err != nil {
			return err
		}
		if frame.angles != nil && frame.axes != nil {
			frame.phase = "mesh update read axis"
			if int(frame.index) >= len(frame.axes) {
				return errors.New("cached Axis.Z lacks reached storage")
			}

			if len(data.Axes) == 0 || &data.Axes[0] != &frame.axes[0] {
				return errors.New("cached Axis allocation no longer has its current Data owner")
			}
			axisZ := frame.axes[frame.index].Z
			axisY := frame.axes[frame.index].Y
			axisX := frame.axes[frame.index].X
			frame.phase = "mesh update read angle"
			if int(frame.index) >= len(frame.angles) {
				return errors.New("cached Angle lacks reached storage")
			}
			if len(data.Angles) == 0 || &data.Angles[0] != &frame.angles[0] {
				return errors.New("cached Angle allocation no longer has its current Data owner")
			}
			angle := frame.angles[frame.index]
			frame.phase = "mesh update build rotation"
			rotation, err := particleMeshAxisAngle(angle, axisX, axisY, axisZ)
			if err != nil {
				return err
			}
			frame.phase = "mesh update write rotation"
			if err := frame.child.StoreMeshUpdateLocalRotation(rotation); err != nil {
				return err
			}
		}
		sizes, radii := data.Sizes, data.Radii
		frame.phase = "mesh update read size"
		if int(frame.index) >= len(sizes) {
			return errors.New("Size lacks reached storage")
		}
		size := sizes[frame.index]
		frame.phase = "mesh update read radius"
		if int(frame.index) >= len(radii) {
			return errors.New("Radius lacks reached storage")
		}
		radius := radii[frame.index]
		if !particleMeshFinite(size) || !particleMeshFinite(radius) {
			return errors.New("Size/Radius are outside the finite PC24 operand contract")
		}
		product := pc24.Mul(float64(size), float64(radius))
		frame.phase = "mesh update write scale"
		if err := frame.child.StoreMeshUpdateLocalScale(float32(math.Abs(product))); err != nil {
			return err
		}
		frame.phase = "mesh update read description"
		if int(frame.index) >= len(frame.descriptions) {
			return errors.New("Age lacks reached captured Description storage")
		}
		age := frame.descriptions[frame.index].Age
		frame.phase = "mesh update resolve tree"
		tree, object, err := frame.child.Resolve()
		if err != nil {
			return err
		}
		if err := tree.Update(object, nap.CurrentUpdate{Time: age, Controllers: true, VisitHidden: true}); err != nil {
			return err
		}
		frame.cursor++
		frame.phase = "mesh update advance"
		data, err = borrowCurrentParticleData(capturedData)
		if err != nil {
			return err
		}
		if uint16(frame.cursor) >= data.Active {
			return nil
		}

	}
}

func particleMeshFinite(value float32) bool {
	return math.Float32bits(value)&0x7f800000 != 0x7f800000
}

func particleMeshAxisAngle(angle, axisX, axisY, axisZ float32) ([9]float32, error) {
	if !particleMeshFinite(angle) || math.Abs(float64(angle)) >= 0x1p63 {
		return [9]float32{}, errors.New("mesh rotation angle exceeds x87 range")
	}
	sin, cos := pc24.SinCos(float64(angle))
	if !particleMeshFinite(sin) || !particleMeshFinite(cos) {
		return [9]float32{}, errors.New("mesh rotation requires x87 sine and cosine")
	}
	if !particleMeshFinite(axisX) || !particleMeshFinite(axisY) || !particleMeshFinite(axisZ) {
		return [9]float32{}, errors.New("mesh rotation axis must be finite")
	}
	x, y, z := float64(axisX), float64(axisY), float64(axisZ)
	s, c := float64(sin), float64(cos)
	k := pc24.Sub(1, c)
	xk := pc24.Mul(x, k)
	xy := pc24.Mul(y, xk)
	xz := float32(pc24.Mul(xk, z))
	yz := float32(pc24.Mul(pc24.Mul(k, y), z))
	sx := float32(pc24.Mul(s, x))
	sy := float32(pc24.Mul(s, y))
	sz := pc24.Mul(s, z)
	return [9]float32{
		float32(pc24.Add(pc24.Mul(pc24.Mul(x, x), k), c)),
		float32(pc24.Add(sz, xy)),
		float32(pc24.Sub(float64(xz), float64(sy))),
		float32(pc24.Sub(xy, sz)),
		float32(pc24.Add(pc24.Mul(pc24.Mul(y, y), k), c)),
		float32(pc24.Add(float64(sx), float64(yz))),
		float32(pc24.Add(float64(sy), float64(xz))),
		float32(pc24.Sub(float64(yz), float64(sx))),
		float32(pc24.Add(pc24.Mul(pc24.Mul(z, z), k), c)),
	}, nil
}
