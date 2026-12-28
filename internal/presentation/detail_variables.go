// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"bonasusx5/internal/pc24"
)

type DetailFaderSource struct {
	Keys      DetailCurve
	Variables DetailVariables
}

type DetailVariables []detailVariable

type detailVariable struct {
	key        int
	at         bool
	expression string
}

const detailCameraMaximum = "CAMERA_MAX_DISTANCE"

var detailDecimalPrefix = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func scanDetailFloat(text string) (float32, bool, error) {
	token := strings.TrimLeft(text, " \t\r\n\v\f")
	number := detailDecimalPrefix.FindString(token)
	if number == "" {
		word := strings.ToLower(strings.TrimLeft(token, "+-"))
		if strings.HasPrefix(word, "nan") || strings.HasPrefix(word, "inf") {
			return 0, false, fmt.Errorf("detail numeric value outside finite CRT admission %q", text)
		}
		return 0, false, nil
	}
	if len(number) < len(token) && strings.ContainsRune("xXeE", rune(token[len(number)])) {
		return 0, false, fmt.Errorf("unqualified detail numeric prefix %q", text)
	}
	value, err := strconv.ParseFloat(number, 32)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false, fmt.Errorf("detail numeric value outside finite F32 admission %q", text)
	}
	return float32(value), true, nil
}

func detailWord(text string) (value float32, symbol string, err error) {
	text = strings.Trim(text, " \t\r\n\v\f")
	if symbol, ok := strings.CutPrefix(text, "%"); ok {
		return 0, symbol, nil
	}
	value, assigned, err := scanDetailFloat(text)
	if err != nil {
		return 0, "", err
	}
	if !assigned {
		return 0, "", fmt.Errorf("invalid detail fader numeric value %q", text)
	}
	return value, "", nil
}

func (source *DetailFaderSource) appendKey(x, y string) error {
	at, xSymbol, err := detailWord(x)
	if err != nil {
		return err
	}
	value, ySymbol, err := detailWord(y)
	if err != nil {
		return err
	}
	key := len(source.Keys)
	source.Keys = append(source.Keys, DetailPoint{At: at, Value: value})
	if xSymbol != "" {
		source.Variables = append(source.Variables, detailVariable{key: key, at: true, expression: xSymbol})
	}
	if ySymbol != "" {
		source.Variables = append(source.Variables, detailVariable{key: key, expression: ySymbol})
	}
	return nil
}

func (v DetailVariables) Refresh(keys DetailCurve, cameraMaximum float32) error {
	return v.refresh(keys, func() (float32, error) { return cameraMaximum, nil })
}

func (v DetailVariables) refresh(keys DetailCurve, maximum func() (float32, error)) error {
	for _, variable := range v {
		name, suffix, star := strings.Cut(variable.expression, "*")
		factor := float32(1)
		if star {
			scanned, assigned, err := scanDetailFloat(suffix)
			if err != nil {
				return err
			}
			if assigned {
				factor = scanned
			}

		}
		if len(name) != len(detailCameraMaximum) || !strings.EqualFold(name, detailCameraMaximum) {
			return fmt.Errorf("unknown detail variable %q at key %d (X=%t)", name, variable.key, variable.at)
		}
		if variable.key < 0 || variable.key >= len(keys) {
			return fmt.Errorf("detail variable key %d has no retained key storage", variable.key)
		}
		current, err := maximum()
		if err != nil {
			return err
		}
		if math.IsNaN(float64(current)) || math.IsInf(float64(current), 0) {
			return fmt.Errorf("current detail camera maximum outside finite F32 admission")
		}
		value := float32(pc24.Mul(float64(current), float64(factor)))
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return fmt.Errorf("resolved detail variable %q outside finite F32 admission", variable.expression)
		}
		if variable.at {
			keys[variable.key].At = value
		} else {
			keys[variable.key].Value = value
		}
	}
	return nil
}
