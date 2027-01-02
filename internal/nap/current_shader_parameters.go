// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/fxscan"

type CurrentShaderParameterSnapshot struct {
	Name  string
	Type  uint32
	Words []uint32
}

func (e *currentShaderEffect) initializeParameterWords() {
	e.parameterWords = make([][]uint32, len(e.compiled.Parameters))
	for index, parameter := range e.compiled.Parameters {
		if parameter.TypeID < 0 || parameter.TypeID >= len(e.compiled.Types) ||
			parameter.ValueID < 0 || parameter.ValueID >= len(e.compiled.Values) {
			continue
		}
		value := e.compiled.Values[parameter.ValueID]
		size, ok := currentEffectNumericWordCount(e.compiled.Types[parameter.TypeID])
		if !ok || value.TypeID != parameter.TypeID || uint64(len(value.Words)) != size {
			continue
		}
		e.parameterWords[index] = append([]uint32(nil), value.Words...)
	}
}

func currentEffectNumericWordCount(typ fxscan.FXType) (uint64, bool) {
	if typ.Type < 1 || typ.Type > 3 || typ.Class > 3 ||
		typ.Rows < 1 || typ.Rows > 4 || typ.Columns < 1 || typ.Columns > 4 {
		return 0, false
	}
	if typ.Class == 0 && (typ.Rows != 1 || typ.Columns != 1) ||
		typ.Class == 1 && typ.Rows != 1 {
		return 0, false
	}
	elements := uint64(typ.Elements)
	if elements == 0 {
		elements = 1
	}
	return elements * uint64(typ.Rows) * uint64(typ.Columns), true
}

func (t *CurrentShaderTechnique) parameterWords(index int) (fxscan.FXType, []uint32, error) {
	if t == nil || t.owner == nil || t.effect == nil || t.owner.compiled != t.effect {
		return fxscan.FXType{}, nil, unsupportedCurrent("effect parameter access requires its loaded effect owner")
	}
	if index < 0 || index >= len(t.effect.Parameters) || index >= len(t.owner.parameterWords) {
		return fxscan.FXType{}, nil, unsupportedCurrent("effect parameter index %d is unavailable", index)
	}
	parameter := t.effect.Parameters[index]
	if parameter.TypeID < 0 || parameter.TypeID >= len(t.effect.Types) {
		return fxscan.FXType{}, nil, unsupportedCurrent("effect parameter %s has no qualified type", parameter.Name)
	}
	typ := t.effect.Types[parameter.TypeID]
	size, ok := currentEffectNumericWordCount(typ)
	words := t.owner.parameterWords[index]
	if !ok || len(words) == 0 || uint64(len(words)) != size {
		return fxscan.FXType{}, nil, unsupportedCurrent("effect parameter %s has no complete loaded numeric value", parameter.Name)
	}
	return typ, words, nil
}

func (t *CurrentShaderTechnique) ParameterSnapshot(index int) (CurrentShaderParameterSnapshot, error) {
	return t.ParameterSnapshotInto(nil, index)
}

func (t *CurrentShaderTechnique) ParameterSnapshotInto(dst []uint32, index int) (CurrentShaderParameterSnapshot, error) {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	return CurrentShaderParameterSnapshot{
		Name: t.effect.Parameters[index].Name,
		Type: typ.Type, Words: append(dst[:0], words...),
	}, nil
}

func (t *CurrentShaderTechnique) SetFloat(index int, value uint32) error {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if typ.Type != 3 || typ.Elements != 0 || typ.Rows != 1 || typ.Columns != 1 {
		return unsupportedCurrent("SetFloat requires a nonarray float 1x1 value")
	}
	words[0] = value
	return nil
}

func (t *CurrentShaderTechnique) SetVector(index int, vector [4]uint32) error {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if typ.Type != 3 || typ.Class != 1 || typ.Rows != 1 || (typ.Columns < 2 || typ.Columns > 4) || typ.Elements != 0 {
		return unsupportedCurrent("SetVector requires a nonarray float vector of width 2..4")
	}
	copy(words, vector[:typ.Columns])
	return nil
}

func (t *CurrentShaderTechnique) SetVectorArray(index int, vectors [][4]uint32, count uint32) error {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if typ.Type != 3 || typ.Class != 1 || typ.Rows != 1 || typ.Columns != 4 || typ.Elements == 0 {
		return unsupportedCurrent("SetVectorArray requires a float vector4 array")
	}
	if count > typ.Elements || uint64(count) > uint64(len(vectors)) {
		return unsupportedCurrent("SetVectorArray count %d exceeds parameter capacity %d or input length %d", count, typ.Elements, len(vectors))
	}
	for i := 0; i < int(count); i++ {
		copy(words[4*i:4*i+4], vectors[i][:])
	}
	return nil
}

func (t *CurrentShaderTechnique) SetMatrix(index int, matrix [16]uint32) error {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if typ.Type != 3 || typ.Class != 2 || typ.Elements != 0 ||
		!(typ.Rows == 4 && typ.Columns == 4 || typ.Rows == 3 && typ.Columns == 3) {
		return unsupportedCurrent("SetMatrix requires a nonarray float matrixRows3x3 or4x4")
	}
	for row := 0; row < int(typ.Rows); row++ {
		copy(words[row*int(typ.Columns):(row+1)*int(typ.Columns)], matrix[row*4:row*4+int(typ.Columns)])
	}
	return nil
}

func (t *CurrentShaderTechnique) SetMatrixTransposeArray(index int, matrices [][16]uint32, count uint32) error {
	typ, words, err := t.parameterWords(index)
	if err != nil {
		return err
	}
	if typ.Type != 3 || typ.Class != 2 || typ.Rows != 4 || typ.Columns != 3 || typ.Elements == 0 {
		return unsupportedCurrent("SetMatrixTransposeArray requires a float matrixRows4x3 array")
	}
	if count > typ.Elements || uint64(count) > uint64(len(matrices)) {
		return unsupportedCurrent("SetMatrixTransposeArray count %d exceeds parameter capacity %d or input length %d", count, typ.Elements, len(matrices))
	}
	for element := 0; element < int(count); element++ {
		for row := 0; row < 4; row++ {
			for column := 0; column < 3; column++ {
				words[12*element+3*row+column] = matrices[element][4*column+row]
			}
		}
	}
	return nil
}

func SkinRows35Matrices(rows []uint32, count uint32) ([][16]uint32, error) {
	return SkinRows35MatricesInto(nil, rows, count)
}

func SkinRows35MatricesInto(dst [][16]uint32, rows []uint32, count uint32) ([][16]uint32, error) {
	if uint64(count)*12 > uint64(len(rows)) {
		return dst[:0], unsupportedCurrent("semantic35 matrix input is short for count %d", count)
	}
	matrices := dst
	if matrices == nil || cap(matrices) < int(count) {
		matrices = make([][16]uint32, int(count))
	} else {
		matrices = matrices[:int(count)]
	}
	for i := range matrices {
		copy(matrices[i][:12], rows[12*i:12*i+12])
		matrices[i][12], matrices[i][13], matrices[i][14], matrices[i][15] = 0, 0, 0, 0x3f800000
	}
	return matrices, nil
}
