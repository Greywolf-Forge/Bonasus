// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"

	"bonasusx5/internal/fxscan"
)

func currentGlobalMatrix3Type(typ fxscan.FXType) bool {
	return shaderCString(typ.Semantic) == "GLOBAL" && typ.Type == 3 && typ.Class == 2 &&
		typ.Rows == 3 && typ.Columns == 3 && typ.Elements == 0
}

func currentGlobalMatrix3Default(words []uint32) []byte {
	data := make([]byte, 48)
	for row := 0; row < 3; row++ {
		for column := 0; column < 3; column++ {
			binary.LittleEndian.PutUint32(data[(row*4+column)*4:], words[column*3+row])
		}
	}
	return data
}

func (g *currentShaderGlobal) matrix3() ([16]uint32, error) {
	if g != nil && g.capacity == 64 {
		return g.matrix()
	}
	var result [16]uint32
	if g == nil || g.capacity < 36 || g.known < 36 || len(g.data) < 36 {
		return result, unsupportedCurrent("GLOBAL matrix3 has fewer than nine observed allocated words")
	}
	for row := 0; row < 3; row++ {
		for column := 0; column < 3; column++ {
			result[row*4+column] = binary.LittleEndian.Uint32(g.data[(row*3+column)*4:])
		}
	}
	result[15] = 0x3f800000
	return result, nil
}

func (t *CurrentShaderTechnique) ApplyGlobalInteger(index int) error {
	typ, _, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if !currentGlobalIntegerType(typ) || t.factory == nil {
		return unsupportedCurrent("GLOBAL integer requires its registered scalar int descriptor")
	}
	entry := t.factory.globals[shaderCString(t.effect.Parameters[index].Name)]
	if entry == nil || entry.capacity != 4 || entry.known < 4 || len(entry.data) < 4 {
		return unsupportedCurrent("GLOBAL integer requires four observed allocated bytes")
	}
	return t.SetInteger(index, binary.LittleEndian.Uint32(entry.data))
}

func (t *CurrentShaderTechnique) SetInteger(index int, value uint32) error {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if typ.Type != 2 || typ.Class != 0 || typ.Rows != 1 || typ.Columns != 1 || typ.Elements != 0 {
		return unsupportedCurrent("SetInteger requires a nonarray scalar int")
	}
	words[0] = value
	return nil
}

func (g *currentShaderGlobal) matrixFor(typ fxscan.FXType) ([16]uint32, error) {
	if currentGlobalMatrix3Type(typ) {
		return g.matrix3()
	}
	if currentGlobalMatrixType(typ) {
		return g.matrix()
	}
	return [16]uint32{}, unsupportedCurrent("GLOBAL matrix has no qualified descriptor")
}
