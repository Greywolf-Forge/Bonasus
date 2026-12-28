// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type cameraSourceBasisOperands struct {
	Distance, SmoothTurn, BaseTurn, BasePitch float32
	AutoTurn, SpecialPitch                    uint8
}

type cameraSourceRebuildCalls struct {
	Maximum *float32
	Minimum func() (float32, error)
	Basis   func(cameraSourceBasisOperands) ([9]float32, error)
	Frustum func(*cameraSourceBank) error
}

func (bank *cameraSourceBank) rebuild(calls cameraSourceRebuildCalls) error {
	operands := cameraSourceBasisOperands{
		SmoothTurn: bank.SmoothTurn, BaseTurn: bank.BaseTurn, BasePitch: bank.BasePitch,
		AutoTurn: bank.Flags[cameraSourceAutoTurn], SpecialPitch: bank.Flags[cameraSourceSpecialPitch],
	}
	distance, err := cameraSourceDistance(bank.Zoom, calls.Maximum, calls.Minimum)
	if err != nil {
		return err
	}
	operands.Distance = float32(distance)
	if calls.Basis == nil {
		return &nap.UnsupportedCurrent{Operation: "camera update has no basis provider"}
	}
	matrix, err := calls.Basis(operands)
	if err != nil {
		return err
	}
	zoom := bank.Zoom
	bank.Matrix = matrix
	distance, err = cameraSourceDistance(zoom, calls.Maximum, calls.Minimum)
	if err != nil {
		return err
	}
	bank.Eye = cameraSourceEye(bank.Target, bank.Matrix, float32(distance))
	if calls.Frustum == nil {
		return &nap.UnsupportedCurrent{Operation: "camera update has no frustum provider"}
	}
	return calls.Frustum(bank)
}
