// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"encoding/binary"
	"strings"

	"bonasusx5/internal/fxscan"
)

type CurrentShaderGlobalBackend interface {
	ShaderGlobal(CurrentShaderGlobalRequest) (bool, error)
}

type currentShaderGlobalOp uint8

const (
	currentShaderGlobalRegister currentShaderGlobalOp = iota + 1
	currentShaderGlobalUpdate
	currentShaderGlobalRelease
	currentShaderGlobalObserve
)

type CurrentShaderGlobalRequest struct {
	factory     *currentShaderFactory
	op          currentShaderGlobalOp
	name        string
	kind        uint32
	count       uint32
	data        []byte
	observation *CurrentShaderGlobalObservation
}

type currentShaderGlobal struct {
	name     string
	kind     uint32
	refs     uint32
	capacity uint32
	data     []byte
	known    uint32
}

func (f *currentShaderFactory) shaderGlobal(op currentShaderGlobalOp, name string, kind, count uint32, data []byte) (bool, error) {
	if f == nil {
		return false, nil
	}
	backend, ok := f.backend.(CurrentShaderGlobalBackend)
	if !ok {
		return false, unsupportedCurrent("shader GLOBAL requires the current renderer transport receiver")
	}
	var input []byte
	if data != nil {
		input = make([]byte, len(data))
		copy(input, data)
	}
	return backend.ShaderGlobal(CurrentShaderGlobalRequest{
		factory: f, op: op, name: strings.Clone(shaderCString(name)), kind: kind, count: count, data: input,
	})
}

func (b currentAssetShaderBackend) ShaderGlobal(request CurrentShaderGlobalRequest) (bool, error) {
	if b.assets == nil || b.assets.geometry == nil {
		return false, unsupportedCurrent("shader GLOBAL has no currently attached renderer transport")
	}
	receiver, ok := b.assets.geometry.(CurrentShaderGlobalBackend)
	if !ok {
		return false, unsupportedCurrent("shader GLOBAL requires the current renderer transport receiver")
	}
	return receiver.ShaderGlobal(request)
}

func (a *CurrentAssets) UpdateShaderGlobal(name string, byteCount uint32, data []byte) (bool, error) {
	if a == nil || a.shaderFactory == nil {
		return false, nil
	}
	return a.shaderFactory.shaderGlobal(currentShaderGlobalUpdate, name, 0, byteCount, data)
}

func (r CurrentShaderGlobalRequest) FrameOperation() bool {
	return r.op == currentShaderGlobalUpdate || r.op == currentShaderGlobalObserve
}

func (r CurrentShaderGlobalRequest) Apply() (bool, error) {
	if r.op == currentShaderGlobalObserve {
		return r.captureObservation()
	}
	if r.op != currentShaderGlobalRegister && r.op != currentShaderGlobalUpdate && r.op != currentShaderGlobalRelease {
		return false, unsupportedCurrent("shader GLOBAL request has no reached factory operation")
	}
	if r.factory == nil {
		return false, nil
	}
	name := shaderCString(r.name)
	entry := r.factory.globals[name]
	switch r.op {
	case currentShaderGlobalRegister:
		if entry != nil {
			if entry.kind != r.kind {
				return false, nil
			}
			entry.refs++
			r.factory.observedGlobals = nil
			return true, nil
		}
		entry = &currentShaderGlobal{name: strings.Clone(name), kind: r.kind}
		if err := entry.store(r.count, r.data); err != nil {
			return false, err
		}
		entry.refs++
		if r.factory.globals == nil {
			r.factory.globals = make(map[string]*currentShaderGlobal)
		}
		r.factory.globals[entry.name] = entry
		r.factory.observedGlobals = nil
		return true, nil
	case currentShaderGlobalUpdate:
		if entry == nil {
			return false, nil
		}
		if err := entry.store(r.count, r.data); err != nil {
			return false, err
		}
		r.factory.observedGlobals = nil
		return true, nil
	case currentShaderGlobalRelease:
		if entry == nil {
			return false, nil
		}

		if entry.refs == 1 {
			delete(r.factory.globals, name)
		}
		entry.refs--
		r.factory.observedGlobals = nil
		if entry.refs == 0 {
			entry.name = ""
			entry.data = nil
			entry.capacity, entry.known = 0, 0
		}
		return true, nil
	}
	panic("unreachable GLOBAL operation")
}

func (g *currentShaderGlobal) store(count uint32, data []byte) error {
	if data != nil && uint64(len(data)) < uint64(count) {
		return unsupportedCurrent("shader GLOBAL input has fewer bytes than its explicit count")
	}
	if g.capacity < count {
		g.data = nil
		g.known = 0
		g.capacity = count
		g.data = make([]byte, count)
	}
	if data != nil {
		copy(g.data[:count], data[:count])
		if count > g.known {
			g.known = count
		}
	}
	return nil
}

func (f *currentShaderFactory) releaseGlobal(name string) (bool, error) {
	return f.shaderGlobal(currentShaderGlobalRelease, name, 0, 0, nil)
}

type currentShaderGlobalLoad struct {
	factory      *currentShaderFactory
	registerNext int
	usageNext    int
	releaseNext  int
	used         []bool
	techniques   [][]bool
	ready        bool
}

func currentGlobalMatrixType(typ fxscan.FXType) bool {
	return shaderCString(typ.Semantic) == "GLOBAL" && typ.Type == 3 && typ.Class == 2 &&
		typ.Rows == 4 && typ.Columns == 4 && typ.Elements == 0
}

func currentGlobalVectorType(typ fxscan.FXType) bool {
	return shaderCString(typ.Semantic) == "GLOBAL" && typ.Type == 3 && typ.Class == 1 &&
		typ.Rows == 1 && typ.Columns >= 2 && typ.Columns <= 4 && typ.Elements == 0
}

func currentGlobalVector3Type(typ fxscan.FXType) bool {
	return currentGlobalVectorType(typ) && typ.Columns == 3
}

func currentGlobalVector4ArrayType(typ fxscan.FXType) bool {
	return shaderCString(typ.Semantic) == "GLOBAL" && typ.Type == 3 && typ.Class == 1 &&
		typ.Rows == 1 && typ.Columns == 4 && typ.Elements >= 2 && typ.Elements <= 96
}

func currentGlobalFloatType(typ fxscan.FXType) bool {
	return shaderCString(typ.Semantic) == "GLOBAL" && typ.Type == 3 && typ.Class == 0 &&
		typ.Rows == 1 && typ.Columns == 1 && typ.Elements == 0
}

func currentGlobalIntegerType(typ fxscan.FXType) bool {
	return shaderCString(typ.Semantic) == "GLOBAL" && typ.Type == 2 && typ.Class == 0 &&
		typ.Rows == 1 && typ.Columns == 1 && typ.Elements == 0
}

func currentGlobalParameterLayout(typ fxscan.FXType, annotations []fxscan.FXAnnotation) (kind, byteCount uint32, qualified bool) {
	if currentGlobalMatrixType(typ) {
		return 9, 64, true
	}
	if currentGlobalMatrix3Type(typ) {

		return 8, 48, true
	}
	if currentGlobalVectorType(typ) && len(annotations) == 0 {
		switch typ.Columns {
		case 2:
			return 5, 8, true
		case 3:
			return 6, 12, true
		case 4:
			return 7, 16, true
		}
	}
	if currentGlobalFloatType(typ) && len(annotations) == 0 {
		return 4, 4, true
	}
	if currentGlobalIntegerType(typ) && len(annotations) == 0 {
		return 3, 4, true
	}
	if currentGlobalVector4ArrayType(typ) && len(annotations) == 0 {

		return 14, 16 * typ.Elements, true
	}
	return 0, 0, false
}

func currentGlobalParameterDefault(effect *currentShaderEffect, index int) ([]byte, error) {
	if effect == nil || effect.compiled == nil || index < 0 || index >= len(effect.compiled.Parameters) {
		return nil, unsupportedCurrent("GLOBAL parameter requires its loaded parameter owner")
	}
	parameter := effect.compiled.Parameters[index]
	if parameter.TypeID < 0 || parameter.TypeID >= len(effect.compiled.Types) {
		return nil, unsupportedCurrent("GLOBAL parameter has no qualified type")
	}
	_, byteCount, qualified := currentGlobalParameterLayout(effect.compiled.Types[parameter.TypeID], parameter.Annotations)
	if !qualified {
		return nil, unsupportedCurrent("GLOBAL parameter requires a qualified matrixRows4x4, unannotated nonarray float2..4, float or int scalar, or float4 array2..96")
	}
	if parameter.ValueID < 0 || parameter.ValueID >= len(effect.compiled.Values) {
		return nil, unsupportedCurrent("GLOBAL parameter has no complete compiled default")
	}
	value := effect.compiled.Values[parameter.ValueID]
	if currentGlobalMatrix3Type(effect.compiled.Types[parameter.TypeID]) {
		if value.TypeID != parameter.TypeID || len(value.Words) != 9 {
			return nil, unsupportedCurrent("GLOBAL matrix3 has no complete compiled default")
		}
		return currentGlobalMatrix3Default(value.Words), nil
	}
	if value.TypeID != parameter.TypeID || uint64(len(value.Words))*4 != uint64(byteCount) {
		return nil, unsupportedCurrent("GLOBAL parameter has no complete compiled default")
	}
	data := make([]byte, byteCount)
	for i, word := range value.Words {
		binary.LittleEndian.PutUint32(data[i*4:], word)
	}
	return data, nil
}

func (library *currentEffectLibrary) checkGlobalParameterOrder(effectIndex, parameterIndex int) error {
	effect := library.effects[effectIndex]
	parameter := effect.compiled.Parameters[parameterIndex]
	typ := effect.compiled.Types[parameter.TypeID]
	if shaderCString(typ.Semantic) != "GLOBAL" {
		return nil
	}
	_, _, qualified := currentGlobalParameterLayout(typ, parameter.Annotations)
	firstDefault := parameterIndex
	for priorEffectIndex := 0; priorEffectIndex <= effectIndex; priorEffectIndex++ {
		priorEffect := library.effects[priorEffectIndex]
		limit := len(priorEffect.compiled.Parameters)
		if priorEffectIndex == effectIndex {
			limit = parameterIndex
		}
		for priorIndex := 0; priorIndex < limit; priorIndex++ {
			prior := priorEffect.compiled.Parameters[priorIndex]
			priorType := priorEffect.compiled.Types[prior.TypeID]
			if shaderCString(priorType.Semantic) != "GLOBAL" ||
				shaderCString(prior.Name) != shaderCString(parameter.Name) {
				continue
			}
			_, _, priorQualified := currentGlobalParameterLayout(priorType, prior.Annotations)
			if !qualified && !priorQualified {
				continue
			}
			if !qualified || !priorQualified {
				return unsupportedCurrent("GLOBAL %s has an unimplemented same-name parameter type", parameter.Name)
			}
			if priorEffectIndex == effectIndex && firstDefault == parameterIndex {
				firstDefault = priorIndex
			}
		}
	}
	if !qualified || library.registrationProfile.QualifiedFor(library.source) {
		return nil
	}
	for priorEffectIndex := 0; priorEffectIndex < effectIndex; priorEffectIndex++ {
		priorEffect := library.effects[priorEffectIndex]
		for priorIndex, prior := range priorEffect.compiled.Parameters {
			priorType := priorEffect.compiled.Types[prior.TypeID]
			if shaderCString(priorType.Semantic) != "GLOBAL" ||
				shaderCString(prior.Name) != shaderCString(parameter.Name) {
				continue
			}
			data, err := currentGlobalParameterDefault(effect, firstDefault)
			if err != nil {
				return err
			}
			previous, err := currentGlobalParameterDefault(priorEffect, priorIndex)
			if err != nil {
				return err
			}
			if !bytes.Equal(data, previous) {
				return unsupportedCurrent("GLOBAL %s has unresolved same-name compiled-default file order", parameter.Name)
			}
			break
		}
	}
	return nil
}

func (f *currentShaderFactory) initializeGlobalLibrary() error {
	library := f.library
	if library == nil {
		return unsupportedCurrent("CURRENT shader factory library registration is not complete")
	}
	if library.globalFactory != nil && library.globalFactory != f {
		return unsupportedCurrent("GLOBAL library already belongs to another factory")
	}
	library.globalFactory = f
	for !library.globalsReady && library.globalNext < len(library.effects) {
		effect := library.effects[library.globalNext]
		load := &effect.globalLoad
		if load.factory != nil && load.factory != f {
			return unsupportedCurrent("GLOBAL effect already borrows another factory")
		}
		if load.factory == nil {
			load.factory = f
			load.used = make([]bool, len(effect.compiled.Parameters))
			load.techniques = make([][]bool, len(effect.techniques))
			for i, technique := range effect.techniques {
				if technique.factory != nil && technique.factory != f {
					return unsupportedCurrent("GLOBAL technique already borrows another factory")
				}
				technique.factory = f
				load.techniques[i] = make([]bool, len(effect.compiled.Parameters))
			}
		}
		for load.registerNext < len(effect.compiled.Parameters) {
			index := load.registerNext
			if err := library.checkGlobalParameterOrder(library.globalNext, index); err != nil {
				return err
			}
			parameter := effect.compiled.Parameters[index]
			if _, _, qualified := currentGlobalParameterLayout(effect.compiled.Types[parameter.TypeID], parameter.Annotations); qualified {
				if err := f.registerGlobalParameter(effect, index); err != nil {
					return err
				}
			}
			load.registerNext++
		}
		parameterCount := len(effect.compiled.Parameters)
		for load.usageNext < parameterCount*len(effect.techniques) {
			techniqueIndex, index := load.usageNext/parameterCount, load.usageNext%parameterCount
			parameter := effect.compiled.Parameters[index]
			if _, _, qualified := currentGlobalParameterLayout(effect.compiled.Types[parameter.TypeID], parameter.Annotations); qualified {
				used, err := f.backend.ShaderParameterUsed(effect.techniques[techniqueIndex], index)
				if err != nil {
					return err
				}
				load.techniques[techniqueIndex][index] = used
				load.used[index] = load.used[index] || used
			}
			load.usageNext++
		}
		for load.releaseNext < parameterCount {
			index := load.releaseNext
			parameter := effect.compiled.Parameters[index]
			if _, _, qualified := currentGlobalParameterLayout(effect.compiled.Types[parameter.TypeID], parameter.Annotations); qualified && !load.used[index] {

				if _, err := f.releaseGlobal(parameter.Name); err != nil {
					return err
				}
			}
			load.releaseNext++
		}
		load.ready = true
		library.globalNext++
	}
	library.globalsReady = true
	return nil
}

func (f *currentShaderFactory) bindingParameterUsed(t *CurrentShaderTechnique, index int) (bool, error) {
	parameter := t.effect.Parameters[index]
	typ := t.effect.Types[parameter.TypeID]
	if _, _, qualified := currentGlobalParameterLayout(typ, parameter.Annotations); !qualified {
		used, err := f.backend.ShaderParameterUsed(t, index)
		if err != nil {
			return false, err
		}
		if used && shaderCString(typ.Semantic) == "GLOBAL" && typ.Class == 2 {
			return false, unsupportedCurrent("GLOBAL matrix requires literal GLOBAL and nonarray float matrixRows4x4")
		}
		return used, nil
	}
	if t.owner == nil || t.owner.globalLoad.factory != f || !t.owner.globalLoad.ready {
		return false, unsupportedCurrent("GLOBAL usage requires the completed effect-load owner")
	}
	for ordinal, technique := range t.owner.techniques {
		if technique == t {
			return t.owner.globalLoad.techniques[ordinal][index], nil
		}
	}
	return false, unsupportedCurrent("GLOBAL usage lacks its authored technique descriptor")
}

func (t *CurrentShaderTechnique) globalMatrixParameter(index int) (fxscan.FXParameter, error) {
	if t == nil || t.effect == nil || t.owner == nil || t.owner.compiled != t.effect {
		return fxscan.FXParameter{}, unsupportedCurrent("GLOBAL matrix requires its loaded effect owner")
	}
	if index < 0 || index >= len(t.effect.Parameters) {
		return fxscan.FXParameter{}, unsupportedCurrent("GLOBAL matrix parameter index %d is unavailable", index)
	}
	parameter := t.effect.Parameters[index]
	if parameter.TypeID < 0 || parameter.TypeID >= len(t.effect.Types) {
		return fxscan.FXParameter{}, unsupportedCurrent("GLOBAL matrix parameter has no qualified type")
	}
	typ := t.effect.Types[parameter.TypeID]
	if !currentGlobalMatrixType(typ) && !currentGlobalMatrix3Type(typ) {
		return fxscan.FXParameter{}, unsupportedCurrent("GLOBAL matrix requires literal GLOBAL and nonarray float matrixRows3x3 or4x4")
	}
	return parameter, nil
}

func (f *currentShaderFactory) registerGlobalParameter(effect *currentShaderEffect, index int) error {
	if effect == nil || effect.globalLoad.factory != f {
		return unsupportedCurrent("GLOBAL parameter lacks this factory's effect-load owner")
	}
	data, err := currentGlobalParameterDefault(effect, index)
	if err != nil {
		return err
	}
	parameter := effect.compiled.Parameters[index]
	kind, byteCount, _ := currentGlobalParameterLayout(effect.compiled.Types[parameter.TypeID], parameter.Annotations)
	_, err = f.shaderGlobal(currentShaderGlobalRegister, parameter.Name, kind, byteCount, data)
	return err
}

func (t *CurrentShaderTechnique) ApplyGlobalMatrix(index int) error {
	parameter, err := t.globalMatrixParameter(index)
	if err != nil {
		return err
	}
	if t.factory == nil {
		return unsupportedCurrent("GLOBAL matrix has no reached factory registration")
	}
	entry := t.factory.globals[shaderCString(parameter.Name)]
	matrix, err := entry.matrixFor(t.effect.Types[parameter.TypeID])
	if err != nil {
		return err
	}
	return t.SetMatrix(index, matrix)
}

func (g *currentShaderGlobal) matrix() ([16]uint32, error) {
	var matrix [16]uint32
	if g == nil || g.capacity != 64 {
		return matrix, unsupportedCurrent("GLOBAL matrix getter requires an existing 64-byte capacity")
	}
	if g.known < 64 {
		return matrix, unsupportedCurrent("GLOBAL matrix contains unobserved allocator bytes")
	}
	for i := range matrix {
		matrix[i] = binary.LittleEndian.Uint32(g.data[i*4:])
	}
	return matrix, nil
}

func (g *currentShaderGlobal) vector() ([4]uint32, error) {
	var vector [4]uint32
	if g == nil {
		return vector, unsupportedCurrent("GLOBAL vector getter requires an existing entry")
	}
	var needed uint32
	switch g.capacity {
	case 8:
		needed = 8
		vector[3] = 0x3f800000
	case 12:
		needed = 12
		vector[3] = 0x3f800000
	default:
		if g.capacity < 16 {
			return vector, unsupportedCurrent("GLOBAL vector getter cannot read four DWORDs from capacity %d", g.capacity)
		}
		needed = 16
	}
	if g.known < needed || uint64(len(g.data)) < uint64(needed) {
		return [4]uint32{}, unsupportedCurrent("GLOBAL vector contains unobserved or missing allocation bytes")
	}
	for i := uint32(0); i < needed/4; i++ {
		vector[i] = binary.LittleEndian.Uint32(g.data[i*4:])
	}
	return vector, nil
}

func (t *CurrentShaderTechnique) ApplyGlobalVector(index int) error {
	name, err := t.globalVectorParameter(index)
	if err != nil {
		return err
	}
	vector, err := t.factory.globals[name].vector()
	if err != nil {
		return err
	}
	return t.SetVector(index, vector)
}

func (t *CurrentShaderTechnique) globalVectorParameter(index int) (string, error) {
	if t == nil || t.effect == nil || t.owner == nil || t.owner.compiled != t.effect {
		return "", unsupportedCurrent("GLOBAL vector requires its loaded effect owner")
	}
	if index < 0 || index >= len(t.effect.Parameters) {
		return "", unsupportedCurrent("GLOBAL vector parameter index %d is unavailable", index)
	}
	parameter := t.effect.Parameters[index]
	if parameter.TypeID < 0 || parameter.TypeID >= len(t.effect.Types) ||
		!currentGlobalVectorType(t.effect.Types[parameter.TypeID]) || len(parameter.Annotations) != 0 {
		return "", unsupportedCurrent("GLOBAL vector requires an unannotated nonarray float2..4")
	}
	if t.factory == nil {
		return "", unsupportedCurrent("GLOBAL vector has no reached factory registration")
	}
	return shaderCString(parameter.Name), nil
}

func (g *currentShaderGlobal) vectorArray() ([][4]uint32, error) {
	if g == nil {
		return nil, unsupportedCurrent("GLOBAL vector-array getter requires an existing entry")
	}
	count := g.capacity >> 4
	needed := count << 4
	if g.known < needed || uint64(len(g.data)) < uint64(needed) {
		return nil, unsupportedCurrent("GLOBAL vector-array contains unobserved or missing allocation bytes")
	}
	vectors := make([][4]uint32, int(count))
	for i := range vectors {
		for component := range vectors[i] {
			vectors[i][component] = binary.LittleEndian.Uint32(g.data[16*i+4*component:])
		}
	}
	return vectors, nil
}

func (t *CurrentShaderTechnique) ApplyGlobalVectorArray(index int) error {
	name, err := t.globalVectorArrayParameter(index)
	if err != nil {
		return err
	}
	vectors, err := t.factory.globals[name].vectorArray()
	if err != nil {
		return err
	}
	return t.SetVectorArray(index, vectors, uint32(len(vectors)))
}

func (t *CurrentShaderTechnique) globalVectorArrayParameter(index int) (string, error) {
	if t == nil || t.effect == nil || t.owner == nil || t.owner.compiled != t.effect {
		return "", unsupportedCurrent("GLOBAL vector-array requires its loaded effect owner")
	}
	if index < 0 || index >= len(t.effect.Parameters) {
		return "", unsupportedCurrent("GLOBAL vector-array parameter index %d is unavailable", index)
	}
	parameter := t.effect.Parameters[index]
	if parameter.TypeID < 0 || parameter.TypeID >= len(t.effect.Types) ||
		!currentGlobalVector4ArrayType(t.effect.Types[parameter.TypeID]) || len(parameter.Annotations) != 0 {
		return "", unsupportedCurrent("GLOBAL vector-array requires an unannotated float4 array2..96")
	}
	if t.factory == nil {
		return "", unsupportedCurrent("GLOBAL vector-array has no reached factory registration")
	}
	return shaderCString(parameter.Name), nil
}

func (g *currentShaderGlobal) floatValue() (uint32, error) {
	if g == nil || g.capacity != 4 {
		return 0, unsupportedCurrent("GLOBAL float getter requires an existing 4-byte capacity")
	}
	if g.known < 4 || len(g.data) < 4 {
		return 0, unsupportedCurrent("GLOBAL float contains unobserved or missing allocation bytes")
	}
	return binary.LittleEndian.Uint32(g.data), nil
}

func (t *CurrentShaderTechnique) ApplyGlobalFloat(index int) error {
	name, err := t.globalFloatParameter(index)
	if err != nil {
		return err
	}
	value, err := t.factory.globals[name].floatValue()
	if err != nil {
		return err
	}
	return t.SetFloat(index, value)
}

func (t *CurrentShaderTechnique) globalFloatParameter(index int) (string, error) {
	if t == nil || t.effect == nil || t.owner == nil || t.owner.compiled != t.effect {
		return "", unsupportedCurrent("GLOBAL float requires its loaded effect owner")
	}
	if index < 0 || index >= len(t.effect.Parameters) {
		return "", unsupportedCurrent("GLOBAL float parameter index %d is unavailable", index)
	}
	parameter := t.effect.Parameters[index]
	if parameter.TypeID < 0 || parameter.TypeID >= len(t.effect.Types) ||
		!currentGlobalFloatType(t.effect.Types[parameter.TypeID]) || len(parameter.Annotations) != 0 {
		return "", unsupportedCurrent("GLOBAL float requires an unannotated nonarray float scalar")
	}
	if t.factory == nil {
		return "", unsupportedCurrent("GLOBAL float has no reached factory registration")
	}
	return shaderCString(parameter.Name), nil
}
