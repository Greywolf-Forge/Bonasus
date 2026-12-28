//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func currentFlagGlossWorld(world lsystem.DefinitionTransform) ([16]float32, error) {
	var out [16]float32
	out[15] = 1
	for i, destination := range [...]int{0, 1, 2, 4, 5, 6, 8, 9, 10} {
		rotation := world.Rotation[[9]int{0, 3, 6, 1, 4, 7, 2, 5, 8}[i]]
		if math.Float32bits(rotation)&0x7f800000 == 0x7f800000 || math.Float32bits(world.Scale)&0x7f800000 == 0x7f800000 {
			return out, unboundCurrentFlag("Gloss WORLD reached a nonfinite multiplication operand")
		}
		out[destination] = float32(pc24.Mul(float64(world.Scale), float64(rotation)))
	}

	copy(out[12:15], world.Translation[:])
	return out, nil
}

func currentFlagGlossWorldView(world [16]float32, pose *nap.Pose) ([16]float32, error) {
	return flagGlossProduct(world, pose, nil)
}

type packetFlagInputs struct {
	namedRow
	camera nap.CurrentShaderDrawCamera
}

func flagGlossProduct(world [16]float32, pose *nap.Pose, packet *packetFlagInputs) ([16]float32, error) {
	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return [16]float32{}, unboundCurrentFlag("Gloss WORLDVIEW SSE requires RN/masked/noDAZ/noFTZ on the owning Window thread")
	}
	var view [16]float32
	if packet != nil {
		e, b := packet.camera.Eye, packet.camera.Basis
		col := func(i int) [3]float64 { return [3]float64{float64(b[i]), float64(b[i+3]), float64(b[i+6])} }
		view = currentUnitSourceView([3]float64{float64(e[0]), float64(e[1]), float64(e[2])}, col(0), col(1), col(2))
	} else {
		var err error
		view, err = currentUnitGlossView(pose)
		if err != nil {
			return [16]float32{}, err
		}
	}
	for i := range world {
		if math.Float32bits(world[i])&0x7f800000 == 0x7f800000 || math.Float32bits(view[i])&0x7f800000 == 0x7f800000 {
			return [16]float32{}, unboundCurrentFlag("Gloss WORLDVIEW requires finite source matrix inputs")
		}
	}
	var out [16]float32
	pc24.D3DXMatrixMultiplySSE(&out, &world, &view)
	return out, nil
}

func currentFlagGlossMatrices(pose *nap.Pose, object uint32) (worldView, world [16]uint32, err error) {
	return flagGlossMatrices(pose, object, nil)
}
func flagGlossMatrices(pose *nap.Pose, object uint32, packet *packetFlagInputs) (worldView, world [16]uint32, err error) {
	if pose == nil && packet == nil {
		return worldView, world, unboundCurrentFlag("Gloss matrices have no actual CURRENT pose")
	}
	var frame lsystem.DefinitionTransform
	if packet != nil {
		frame, err = packet.DrawWorld()
	} else {
		frame, err = pose.CurrentDrawWorld(object)
	}
	if err != nil {
		return worldView, world, err
	}
	matrix, err := currentFlagGlossWorld(frame)
	if err != nil {
		return worldView, world, err
	}
	product, err := flagGlossProduct(matrix, pose, packet)
	if err != nil {
		return worldView, world, err
	}
	for i := range world {
		world[i] = math.Float32bits(matrix[i])
		worldView[i] = math.Float32bits(product[i])
	}
	return worldView, world, nil
}
