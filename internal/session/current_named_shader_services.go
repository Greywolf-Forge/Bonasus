//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (h *services) bindCurrentNamedLightInputs() error {
	manager, bank := h.graphicsLights, h.render.namedInputs
	if manager == nil && h.graphicsAssets == nil {
		if bank != nil {
			for _, input := range bank.inputs {
				if input.light != nil {
					return errors.New("named light callbacks lost their graphics manager")
				}
			}
		}
		return nil
	}
	if manager != nil && manager.failure != nil {
		return errors.Join(errors.New("named light registration follows a failed graphics bootstrap"), manager.failure)
	}
	if manager == nil || h.graphicsAssets == nil {
		return errors.New("named light registration has an incomplete graphics bootstrap")
	}
	return bank.bindGraphicsLights(manager.units.asset, manager.units.object, manager.mechanical.asset, manager.mechanical.object)
}

func (h *services) publishCurrentNamedShaderInputs() error {
	bank := h.render.namedInputs
	if bank == nil {
		return nil
	}
	if h.landscape != nil {
		fog, err := h.currentFogEffect()
		if err != nil {
			return err
		}
		matrix, err := fog.ShaderMatrix()
		if err != nil {
			return err
		}
		if err := bank.writeFOW(matrix); err != nil {
			return err
		}
	}
	if !h.unitFrame.initialized {
		return &nap.UnsupportedCurrent{Operation: "named shader time has no initialized Engine source"}
	}
	if err := bank.writeFrameTime(math.Float32bits(h.unitFrame.frameTotal)); err != nil {
		return err
	}

	return bank.publish(0, h.graphicsAssets.UpdateShaderGlobal)
}

func (h *services) retireCurrentNamedShaderInputs() {
	h.render.namedInputs.retire()
	h.render.namedInputs = nil
}
