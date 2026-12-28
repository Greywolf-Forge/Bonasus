// SPDX-License-Identifier: MIT
package session

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type currentShaderByteProvider struct {
	source, shadow    []byte
	initial, observed bool
}

func newCurrentShaderByteProvider(source []byte) *currentShaderByteProvider {
	return &currentShaderByteProvider{
		source: source, shadow: make([]byte, len(source)), initial: true,
	}
}

func (p *currentShaderByteProvider) changed() bool {
	if !p.initial && bytes.Equal(p.source, p.shadow) {
		return false
	}
	copy(p.shadow, p.source)
	p.initial = false
	return true
}

type currentShaderLightProvider struct {
	asset      *nap.CurrentAsset
	object     int
	provenance nap.CurrentEffectProvenance
	av         nap.CurrentAVReference
	mode       uint32
	output     [16]byte
}

func (p *currentShaderLightProvider) update() ([]byte, error) {
	if p != nil && !p.av.IsNull() {
		tree, object, err := p.av.Resolve()
		if err != nil {
			return nil, err
		}
		if p.mode == 1 {
			world, err := tree.World(object)
			if err != nil {
				return nil, err
			}
			for i, value := range world.Translation {
				binary.LittleEndian.PutUint32(p.output[i*4:], math.Float32bits(value))
			}
			return p.output[:12], nil
		}
		if p.mode == 2 {
			return nil, &nap.UnsupportedCurrent{Operation: "named AV mode2 has no qualified source output; lpos is not assumed to be Local Translation"}
		}
		state, err := tree.CurrentLight(object)
		if err != nil {
			return nil, err
		}
		if p.mode == 3 {
			kind, err := tree.EffectKind(object)
			if err != nil {
				return nil, err
			}
			if kind != nap.DynamicDirectionalLight {
				return nil, &nap.UnsupportedCurrent{Operation: "named direction on a non-directional NiLight lacks its source payload"}
			}
		}
		return currentShaderLightOutput(state, p.mode, &p.output)
	}
	if p == nil || p.asset == nil || p.asset.Origin == nil {
		return nil, errors.New("named light callback has no physical source")
	}
	if err := p.provenance.Admit(); err != nil {
		return nil, err
	}
	tree := p.asset.Origin.Tree()
	ref, err := tree.EffectReference(p.object)
	if err != nil {
		return nil, err
	}
	if !p.provenance.Matches(ref) {
		return nil, &nap.UnsupportedCurrent{Operation: "named light callback changed physical owner"}
	}
	capture, err := tree.CaptureCurrentLight(p.object)
	if err != nil {
		return nil, err
	}
	if err := capture.Admit(); err != nil {
		return nil, err
	}
	light, err := capture.Light()
	if err != nil {
		return nil, err
	}
	if light.Kind != nap.DynamicDirectionalLight {
		return nil, &nap.UnsupportedCurrent{Operation: "named light callback is not Directional"}
	}
	return currentShaderLightOutput(light.State, p.mode, &p.output)
}

func currentShaderLightOutput(state nap.CurrentLightState, mode uint32, output *[16]byte) ([]byte, error) {
	var value nap.NIFVec3
	count := 12
	switch mode {
	case 3:
		value, count = state.Direction, 16
	case 6:
		value = state.Value.Diffuse
	case 4:
		value = state.Value.Ambient
	case 5:
		value, count = state.Value.Ambient, 16
	case 7:
		value, count = state.Value.Diffuse, 16
	case 8:
		value = state.Value.Specular
	case 9:
		value, count = state.Value.Specular, 16
	default:
		return nil, &nap.UnsupportedCurrent{Operation: "named light callback mode has no qualified output"}
	}
	if mode == 4 || mode == 6 || mode == 8 {
		dimmer := float64(state.Value.Dimmer)
		value.X = float32(pc24.Mul(float64(value.X), dimmer))
		value.Y = float32(pc24.Mul(float64(value.Y), dimmer))
		value.Z = float32(pc24.Mul(float64(value.Z), dimmer))
	}
	for i, v := range [...]float32{value.X, value.Y, value.Z} {
		binary.LittleEndian.PutUint32(output[i*4:], math.Float32bits(v))
	}
	if count == 16 {
		binary.LittleEndian.PutUint32(output[12:], 0)
	}
	return output[:count], nil
}

type currentNamedShaderInput struct {
	scope    uint32
	scopeAV  nap.CurrentAVReference
	name     string
	provider *currentShaderByteProvider
	light    *currentShaderLightProvider
}

type currentNamedShaderInputs struct {
	fow       [64]byte
	frameTime [4]byte
	inputs    []currentNamedShaderInput
	retired   bool
}

func newCurrentNamedShaderInputs() *currentNamedShaderInputs {
	bank := &currentNamedShaderInputs{}
	bank.inputs = append(bank.inputs, currentNamedShaderInput{
		scope: 0, name: "mtxFOW", provider: newCurrentShaderByteProvider(bank.fow[:]),
	})
	return bank
}

type currentShaderLightSource struct {
	asset  *nap.CurrentAsset
	object int
}

func (b *currentNamedShaderInputs) bindUnitLight(asset *nap.CurrentAsset, object int) error {
	return b.bindLightGroups([]currentShaderLightSource{{asset, object}})
}

func (b *currentNamedShaderInputs) bindGraphicsLights(unit *nap.CurrentAsset, unitObject int, mech *nap.CurrentAsset, mechObject int) error {
	if err := b.bindLightGroups([]currentShaderLightSource{{unit, unitObject}, {mech, mechObject}}); err != nil {
		return err
	}

	return b.bindFrameTime()
}

func (b *currentNamedShaderInputs) bindLightGroups(sources []currentShaderLightSource) error {
	if b == nil || b.retired {
		return errors.New("named shader bank is outside its Engine lifetime")
	}
	registrations := [...][3]struct {
		name string
		mode uint32
	}{
		{{"f3UnitLightDir", 3}, {"f3UnitLightDiffuse", 6}, {"f3UnitAmbientColor", 4}},
		{{"f3MechLightDir", 3}, {"f3MechLightDiffuse", 6}, {"f3MechAmbientColor", 4}},
	}
	if len(sources) != 1 && len(sources) != len(registrations) {
		return &nap.UnsupportedCurrent{Operation: "named light registration requires the reached Unit or Unit/Mech prefix"}
	}
	if len(b.inputs) == 0 || b.inputs[0].name != "mtxFOW" || b.inputs[0].scope != 0 ||
		b.inputs[0].provider == nil || b.inputs[0].light != nil {
		return &nap.UnsupportedCurrent{Operation: "named light registration lost the preceding FOW provider"}
	}

	timeTail := 0
	if len(sources) == len(registrations) && len(b.inputs) == 2+3*len(sources) &&
		b.inputs[len(b.inputs)-1].name == "fFrameTime" {
		timeTail = 1
	}
	for group, source := range sources {
		if source.asset == nil || source.asset.Origin == nil {
			return errors.New("named light registration has no physical source")
		}
		ref, err := source.asset.Origin.Tree().EffectReference(source.object)
		if err != nil {
			return err
		}
		provenance := ref.Provenance()
		if provenance.Kind() != nap.DynamicDirectionalLight {
			return &nap.UnsupportedCurrent{Operation: "named light registration is not Directional"}
		}
		if err := provenance.Admit(); err != nil {
			return err
		}
		start := 1 + group*len(registrations[group])
		remaining := len(b.inputs) - timeTail - start
		if remaining < 0 || (remaining > 0 && remaining < len(registrations[group])) {
			return &nap.UnsupportedCurrent{Operation: "named light registration has an incomplete callback group"}
		}
		if remaining == 0 {
			for _, registration := range registrations[group] {
				b.inputs = append(b.inputs, currentNamedShaderInput{
					scope: 0, name: registration.name,
					light: &currentShaderLightProvider{asset: source.asset, object: source.object, provenance: provenance, mode: registration.mode},
				})
			}
			continue
		}
		for index, registration := range registrations[group] {
			input := b.inputs[start+index]
			p := input.light
			if p == nil || input.provider != nil || input.scope != 0 ||
				input.name != registration.name || p.mode != registration.mode ||
				p.asset != source.asset || p.object != source.object || p.provenance != provenance {
				return &nap.UnsupportedCurrent{Operation: "named light registration differs from its existing physical callbacks"}
			}
		}
	}
	if len(b.inputs)-timeTail != 1+3*len(sources) {
		return &nap.UnsupportedCurrent{Operation: "named light registration has an unqualified callback suffix"}
	}
	return nil
}

func (b *currentNamedShaderInputs) frameTimeProvider() (*currentShaderByteProvider, error) {
	if b == nil || b.retired {
		return nil, errors.New("named shader bank is outside its Engine lifetime")
	}
	if len(b.inputs) == 0 || b.inputs[len(b.inputs)-1].name != "fFrameTime" {
		return nil, nil
	}
	input := b.inputs[len(b.inputs)-1]
	p := input.provider
	if len(b.inputs) != 8 || input.scope != 0 || input.light != nil || p == nil ||
		len(p.source) != 4 || len(p.shadow) != 4 || &p.source[0] != &b.frameTime[0] {
		return nil, &nap.UnsupportedCurrent{Operation: "named frame time lost its complete registration or Engine bank borrow"}
	}
	return p, nil
}

func (b *currentNamedShaderInputs) bindFrameTime() error {
	provider, err := b.frameTimeProvider()
	if err != nil || provider != nil {
		return err
	}
	if len(b.inputs) != 7 {
		return &nap.UnsupportedCurrent{Operation: "named frame time requires the completed Unit/Mech registration prefix"}
	}
	b.inputs = append(b.inputs, currentNamedShaderInput{
		scope: 0, name: "fFrameTime", provider: newCurrentShaderByteProvider(b.frameTime[:]),
	})
	return nil
}

func (b *currentNamedShaderInputs) writeFrameTime(word uint32) error {
	provider, err := b.frameTimeProvider()
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(b.frameTime[:], word)
	if provider != nil {
		provider.observed = true
	}
	return nil
}

func (b *currentNamedShaderInputs) writeFOW(matrix [16]uint32) error {
	if b == nil || b.retired {
		return errors.New("named shader bank is outside its Engine lifetime")
	}
	for i, word := range matrix {
		binary.LittleEndian.PutUint32(b.fow[i*4:], word)
	}
	b.inputs[0].provider.observed = true
	return nil
}

func (b *currentNamedShaderInputs) publish(scope uint32, write func(string, uint32, []byte) (bool, error)) error {
	return b.publishMatching(func(input currentNamedShaderInput) bool {
		return input.scopeAV.IsNull() && input.scope == scope
	}, write)
}

func (b *currentNamedShaderInputs) publishPhysical(scope nap.CurrentAVReference, write func(string, uint32, []byte) (bool, error)) error {
	if scope.IsNull() {
		return errors.New("named shader publication has no physical scope")
	}
	return b.publishMatching(func(input currentNamedShaderInput) bool { return input.scopeAV == scope }, write)
}

func (b *currentNamedShaderInputs) publishMatching(matches func(currentNamedShaderInput) bool, write func(string, uint32, []byte) (bool, error)) error {
	if b == nil || b.retired {
		return errors.New("named shader bank is outside its Engine lifetime")
	}
	if write == nil {
		return errors.New("named shader bank has no current GLOBAL writer")
	}
	for _, input := range b.inputs {
		if !matches(input) {
			continue
		}
		var data []byte
		switch {
		case input.provider != nil && input.light == nil:
			provider := input.provider
			if !provider.observed {
				return &nap.UnsupportedCurrent{Operation: "named shader provider has unobserved source bytes"}
			}
			if !provider.changed() {
				continue
			}
			data = provider.source
		case input.light != nil && input.provider == nil:
			var err error
			data, err = input.light.update()
			if err != nil {
				return err
			}
		default:
			return &nap.UnsupportedCurrent{Operation: "named shader entry has no single qualified provider"}
		}
		if _, err := write(input.name, uint32(len(data)), data); err != nil {
			return err
		}
	}
	return nil
}

func (b *currentNamedShaderInputs) registerAVPosition(scope nap.CurrentAVReference, name string, av nap.CurrentAVReference) error {
	return b.registerAVCallback(scope, name, av, 1)
}

func (b *currentNamedShaderInputs) registerAVCallback(scope nap.CurrentAVReference, name string, av nap.CurrentAVReference, mode uint32) error {
	if b == nil || b.retired || scope.IsNull() || av.IsNull() {
		return errors.New("named AV registration requires the live bank and physical borrows")
	}
	if end := strings.IndexByte(name, 0); end >= 0 {
		name = name[:end]
	}
	b.inputs = append(b.inputs, currentNamedShaderInput{
		scopeAV: scope, name: name, light: &currentShaderLightProvider{av: av, mode: mode},
	})
	return nil
}

func (b *currentNamedShaderInputs) retirePhysical(scope nap.CurrentAVReference) error {
	if b == nil || b.retired || scope.IsNull() {
		return errors.New("named shader retirement has no live physical scope")
	}
	for i := 0; i < len(b.inputs); {
		if b.inputs[i].scopeAV != scope {
			i++
			continue
		}
		retireCurrentNamedShaderInput(&b.inputs[i])
		copy(b.inputs[i:], b.inputs[i+1:])
		b.inputs[len(b.inputs)-1] = currentNamedShaderInput{}
		b.inputs = b.inputs[:len(b.inputs)-1]
	}
	return nil
}

func retireCurrentNamedShaderInput(input *currentNamedShaderInput) {
	if provider := input.provider; provider != nil {
		provider.shadow = nil
		provider.source = nil
	}
	if light := input.light; light != nil {
		*light = currentShaderLightProvider{object: -1}
	}
	*input = currentNamedShaderInput{}
}

func (b *currentNamedShaderInputs) retire() {
	if b == nil || b.retired {
		return
	}
	for i := range b.inputs {
		retireCurrentNamedShaderInput(&b.inputs[i])
	}
	b.inputs = nil
	b.retired = true
}
