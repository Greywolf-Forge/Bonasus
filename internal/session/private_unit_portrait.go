//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type privateUnitPortraitQueries interface {
	KFM() (string, error)
	ShaderNIF() (string, error)
	NIF() (string, error)
	ActAsLand() (bool, error)
	ActAsAir() (bool, error)
	Scale() (float32, error)
	InterfaceScale() (float32, error)
	ShadowScale() (float32, error)
	ShadowNIF() (string, error)
}

func unitPortraitShaderVersion(vertex, pixel uint32) bool { return vertex != 0 && pixel >= 11 }

func preparePrivateUnitPortrait(q privateUnitPortraitQueries, useShader func() (bool, error), domain int32, background bool, callerScale float32) (out gfc.UnitPortraitConstruction, err error) {
	if out.KFM, err = q.KFM(); err != nil {
		return out, err
	}
	shader, err := useShader()
	if err != nil {
		return out, err
	}
	if shader {
		if out.NIF, err = q.ShaderNIF(); err != nil {
			return out, err
		}
	}
	if out.NIF == "" {
		if out.NIF, err = q.NIF(); err != nil {
			return out, err
		}
	}
	switch domain {
	case 2, 3:
		out.Show = 1
	case 0:
		out.Show = 2
	case 1:
		out.Show = 3
	}
	land, err := q.ActAsLand()
	if err != nil {
		return out, err
	}
	if land {
		out.Show = 1
	} else {
		air, err := q.ActAsAir()
		if err != nil {
			return out, err
		}
		if air {
			out.Show = 3
		}
	}
	switch out.Show {
	case 3:
		out.CameraMode = 1
	case 2:
		out.CameraMode = 2
	}
	if !background {
		out.Show = 0
	}
	out.Action = 1000
	scale, err := q.Scale()
	if err != nil {
		return out, err
	}
	interfaceScale, err := q.InterfaceScale()
	if err != nil {
		return out, err
	}
	out.Scale = float32(pc24.Mul(pc24.Mul(float64(interfaceScale), float64(scale)), float64(callerScale)))
	return out, nil
}

func privateUnitPortraitShadow(q privateUnitPortraitQueries, background bool, show int32) (out gfc.UnitPortraitShadow, err error) {
	if !background || show == 3 {
		return out, nil
	}
	if out.Scale, err = q.ShadowScale(); err != nil {
		return out, err
	}
	if out.NIF, err = q.ShadowNIF(); err != nil {
		return out, err
	}

	out.Present = out.NIF != ""
	return out, nil
}

func privateUnitPortraitSpec(id presentation.PrivateSceneIdentity, w gfc.ScreenWidget) (PrivateSceneSpec, error) {
	if !w.HasUnitPortraitInvocation() {
		return PrivateSceneSpec{}, errors.New("private UnitPortrait has no ordinary source invocation")
	}
	c, err := w.Portrait.Invocation.Construction()
	if err != nil {
		return PrivateSceneSpec{}, err
	}
	spec := PrivateSceneSpec{Identity: id, NIF: c.NIF, KFM: c.KFM, Action: c.Action,
		Show: c.Show, CameraMode: c.CameraMode, Scale: c.Scale,
		Width: w.Rect.Width, Height: w.Rect.Height, unitPortrait: w.Portrait.Invocation}
	if math.IsNaN(float64(spec.Scale)) || math.IsInf(float64(spec.Scale), 0) {
		return spec, errors.New("private scene has nonfinite source scale")
	}
	return spec, nil
}

func (s *PrivateScene) attachUnitPortrait() error {
	if err := s.check(); err != nil {
		return err
	}
	if s.spec.unitPortrait == nil || !s.unitAttached || !s.constructed || s.detached || s.terminal {
		return errors.New("UnitPortrait tail has no attached physical allocation")
	}
	shadow, err := s.spec.unitPortrait.Shadow()
	if err != nil {
		s.failure = err
		return err
	}
	if !shadow.Present {
		return nil
	}
	return s.AppendSourceAttachment(shadow.NIF, shadow.Scale)
}

func (s *PrivateScene) unitPortraitEnvironment() (string, error) {
	switch s.spec.Show {
	case 1:
		return InterfaceGraphic(s.provider, "CIVILOPEDIA_ANCIENT_BATTLEGROUND")
	case 2:
		return InterfaceGraphic(s.provider, "CIVILOPEDIA_WATER_ENVIRONMENT")
	case 3:
		return InterfaceGraphic(s.provider, "CIVILOPEDIA_SKY_ENVIRONMENT")
	default:
		return "", errors.New("UnitPortrait has no reached Show environment")
	}
}
