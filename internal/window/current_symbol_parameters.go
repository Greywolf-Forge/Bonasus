// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"fmt"
	"math"
)

type currentSymbolParameterReceiver interface {
	ApplyGlobalMatrix(int) error
	ApplyGlobalInteger(int) error
}

func applyCurrentSymbolShaderPrefix(receiver currentSymbolParameterReceiver, capture func(int) error) error {
	for parameter := 0; parameter < 5; parameter++ {
		var err error
		if parameter < 4 {
			err = receiver.ApplyGlobalMatrix(parameter)
		} else {
			err = receiver.ApplyGlobalInteger(parameter)
		}
		if err != nil {
			return err
		}
		if err := capture(parameter); err != nil {
			return err
		}
	}
	return nil
}

func currentSymbolParameterValue(parameter int, value nap.CurrentShaderParameterSnapshot, upload func(string, []uint32) error) error {
	names := [...]string{"m_Yield1Matrix", "m_Yield2Matrix", "m_Yield3Matrix", "mtxFOW", "dwAlphaColor"}
	if parameter < 0 || parameter >= len(names) || value.Name != names[parameter] {
		return unboundCurrentSymbol("detached parameter lost its reached descriptor")
	}
	words, kind := 9, uint32(3)
	if parameter == 3 {
		words = 16
	}
	if parameter == 4 {
		words, kind = 1, 2
	}
	if value.Type != kind || len(value.Words) != words {
		return unboundCurrentSymbol("detached parameter lost its exact type/extent")
	}
	if parameter < 3 {
		for column, suffix := range []string{"x", "y"} {
			columnWords := []uint32{value.Words[column], value.Words[3+column], value.Words[6+column]}
			if err := upload(fmt.Sprintf("symbol_m%d_%s", parameter, suffix), columnWords); err != nil {
				return err
			}
		}
		return nil
	}
	if parameter == 3 {
		for row := range 4 {
			if err := upload(fmt.Sprintf("symbol_fow%d", row), value.Words[row*4:row*4+4]); err != nil {
				return err
			}
		}
		return nil
	}
	word := value.Words[0]
	factor := []uint32{math.Float32bits(float32((word>>16)&255) / 255), math.Float32bits(float32((word>>8)&255) / 255), math.Float32bits(float32(word&255) / 255), math.Float32bits(float32(word>>24) / 255)}
	return upload("symbol_factor", factor)
}
