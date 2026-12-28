// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"
	"math"

	"bonasusx5/internal/nap"
)

type currentTextureEffectProjection struct {
	observation *nap.CurrentEffectObservation
	state       nap.CurrentTextureEffectState
	rows        [2][4]float32
}

func currentType1TextureProjection(observation *nap.CurrentEffectObservation) (currentTextureEffectProjection, error) {
	if observation == nil || observation.Kind() != nap.DynamicTextureEffect {
		return currentTextureEffectProjection{}, errors.New("projected texture requires an actual TextureEffect observation")
	}
	state, err := observation.TextureEffect()
	if err != nil {
		return currentTextureEffectProjection{}, err
	}
	rows, err := currentType1Generation0Rows(state)
	if err != nil {
		return currentTextureEffectProjection{}, err
	}
	return currentTextureEffectProjection{observation: observation, state: state, rows: rows}, nil
}

func currentType1Generation0Rows(state nap.CurrentTextureEffectState) ([2][4]float32, error) {
	var rows [2][4]float32
	if state.Value.Type != 1 || state.Value.Generation != 0 {
		return rows, &nap.UnsupportedCurrent{Operation: "texture projection requires its actual Type1/Generation0 receiver"}
	}
	if state.Value.Clip {
		return rows, &nap.UnsupportedCurrent{Operation: "clipped Type1 texture requires its separate plane/stage receiver"}
	}
	if !state.DerivedObserved {
		return rows, &nap.UnsupportedCurrent{Operation: "texture projection has no observed derived P/T"}
	}
	p, offset := state.DerivedProjection, state.DerivedTranslation
	rows = [2][4]float32{{p[0], p[1], p[2], offset.X}, {p[3], p[4], p[5], offset.Y}}
	for _, row := range rows {
		for _, value := range row {
			if !currentTextureFinite(float64(value)) {
				return [2][4]float32{}, errors.New("nonfinite reached texture UV coefficient")
			}
		}
	}

	return rows, nil
}

type currentTexturePositionFrame struct {
	known           bool
	sourceFromInput [3][4]float64
}

func currentSourceWorldTextureFrame() currentTexturePositionFrame {
	return currentTexturePositionFrame{known: true, sourceFromInput: [3][4]float64{
		{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0},
	}}
}

func currentCanonicalMapTextureFrame(size image.Point, plot float32) (currentTexturePositionFrame, error) {
	return currentModelMapTextureFrame(size, plot,
		[12]float32{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}, [3]float32{})
}

func currentModelMapTextureFrame(size image.Point, plot float32, model [12]float32, imageShift [3]float32) (currentTexturePositionFrame, error) {
	if size.X <= 0 || size.Y <= 0 || !(plot > 0) || !currentTextureFinite(float64(plot)) {
		return currentTexturePositionFrame{}, errors.New("texture coordinate frame requires actual map extent and plot size")
	}
	for _, value := range model {
		if !currentTextureFinite(float64(value)) {
			return currentTexturePositionFrame{}, errors.New("nonfinite texture coordinate model transform")
		}
	}
	for _, value := range imageShift {
		if !currentTextureFinite(float64(value)) {
			return currentTexturePositionFrame{}, errors.New("nonfinite texture coordinate image shift")
		}
	}
	scale := float64(plot)
	var out currentTexturePositionFrame
	out.known = true
	for column := 0; column < 3; column++ {
		out.sourceFromInput[0][column] = scale * float64(model[3*column])
		out.sourceFromInput[1][column] = -scale * float64(model[3*column+2])
		out.sourceFromInput[2][column] = scale * float64(model[3*column+1])
	}
	out.sourceFromInput[0][3] = scale * (float64(model[9]) - float64(imageShift[0]) - float64(size.X)/2)
	out.sourceFromInput[1][3] = scale * (float64(size.Y)/2 - (float64(model[11]) - float64(imageShift[2])))
	out.sourceFromInput[2][3] = scale * (float64(model[10]) - float64(imageShift[1]))
	return out, nil
}

func (p currentTextureEffectProjection) inFrame(frame currentTexturePositionFrame) ([2][4]float32, error) {
	var out [2][4]float32
	if p.observation == nil || !frame.known {
		return out, errors.New("texture UV composition requires observed effect and input frame")
	}
	for row := range out {
		for column := range out[row] {
			var value float64
			if column == 3 {
				value = float64(p.rows[row][3])
			}
			for axis := 0; axis < 3; axis++ {
				value += float64(p.rows[row][axis]) * frame.sourceFromInput[axis][column]
			}
			if !currentTextureFinite(value) || math.Abs(value) > math.MaxFloat32 {
				return [2][4]float32{}, errors.New("composed texture UV coefficient is outside float32")
			}
			out[row][column] = float32(value)
		}
	}
	return out, nil
}

func currentTextureFinite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }
