// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/lsystem"
)

type currentEnvironmentScope struct {
	known  bool
	effect CurrentEffectReference
}

type CurrentEnvironment struct {
	Object, Import int
	TextureRecord  int32
	SourcePath     string
	Texture        string
	Sampler        NIFTextureEffect
	U, V           NIFVec3
}

func (n *plotCurrentAV) textureEffect() bool {
	return !n.replaced && n.record != nil && n.record.Type == "NiTextureEffect"
}

func (s *CurrentTree) SetEnvironmentEnabled(id int, enabled bool) error {
	if !s.valid(id) || !s.nodes[id].textureEffect() {
		return errors.New("invalid CURRENT environment switch target")
	}
	s.nodes[id].effectEnabled = enabled
	return nil
}

func currentEnvironmentSource(record *NIFRecordRange, records []NIFRecordRange) (string, error) {
	if record == nil || record.Type != "NiTextureEffect" || record.Environment == nil {
		return "", errors.New("invalid CURRENT texture effect payload")
	}
	texture := recordLink(*record, "texture")
	if texture >= int32(len(records)) {
		return "", errors.New("invalid CURRENT environment texture reference")
	}
	exclusions := false
	for _, ref := range record.References {
		if ref.Value < 0 || !strings.HasPrefix(ref.Role, "affected-node[") {
			continue
		}
		if int(ref.Value) >= len(records) {
			return "", errors.New("invalid CURRENT effect exclusion")
		}
		exclusions = true
	}
	env := record.Environment
	for _, v := range env.Projection {
		if !finite32(v) {
			return "", errors.New("nonfinite CURRENT environment projection")
		}
	}
	for _, v := range []float32{env.Translation.X, env.Translation.Y, env.Translation.Z} {
		if !finite32(v) {
			return "", errors.New("nonfinite CURRENT environment translation")
		}
	}
	if exclusions {
		return "", unsupportedCurrent("CURRENT environment exclusions require their receiver fold")
	}
	if env.Type != 2 || env.Generation != 2 || env.Clip || env.Projection != ([9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}) || env.Translation != (NIFVec3{}) {
		return "", unsupportedCurrent("CURRENT texture effect requires its authored projection operator")
	}
	if texture < 0 {
		return "", unsupportedCurrent("CURRENT environment has no texture")
	}
	if records[texture].Type != "NiSourceTexture" {
		return "", errors.New("CURRENT environment does not reference a source texture")
	}
	path := records[texture].ExternalTexture
	if path == "" {
		return "", unsupportedCurrent("CURRENT embedded environment texture is unbound")
	}
	return path, nil
}

func (s *CurrentTree) Environment(id int) (*CurrentEnvironment, error) {
	if !s.valid(id) {
		return nil, errors.New("invalid CURRENT environment receiver")
	}
	scope := s.nodes[id].environment
	if !scope.known {
		return nil, unsupportedCurrent("CURRENT environment scope is unobserved")
	}
	if scope.effect.node == nil {
		return nil, nil
	}
	ref := scope.effect
	record, rig, err := ref.environmentRecord()
	if err != nil {
		return nil, err
	}
	path, err := currentEnvironmentSource(record, rig.geometry.Walk.Records)
	if err != nil {
		return nil, err
	}
	object := s.localEffectObject(ref)
	if object < 0 {
		return nil, unsupportedCurrent("CURRENT foreign environment export requires its typed draw provenance")
	}
	effect := s.nodes[object]
	imported := -1
	for i, origin := range s.imports {
		if origin == effect.origin {
			imported = i
			break
		}
	}
	if imported < 0 {
		return nil, errors.New("CURRENT environment has no owning import")
	}
	result := &CurrentEnvironment{Object: object, Import: imported, TextureRecord: recordLink(*record, "texture"), SourcePath: rig.sourcePath, Texture: path, Sampler: *record.Environment}

	if !result.Sampler.Enabled {
		return result, nil
	}
	world, err := ref.world()
	if err != nil {
		return nil, err
	}
	if err := lsystem.ValidateInstanceTransform(world); err != nil {
		return nil, fmt.Errorf("CURRENT environment World: %w", err)
	}
	result.U = NIFVec3{world.Rotation[2], world.Rotation[5], world.Rotation[8]}
	result.V = NIFVec3{-world.Rotation[1], -world.Rotation[4], -world.Rotation[7]}
	return result, nil
}

func (r CurrentEffectReference) environmentRecord() (*NIFRecordRange, *Rig, error) {
	kind, err := r.kind()
	if err != nil {
		return nil, nil, err
	}
	if kind != DynamicTextureEffect {
		return nil, nil, errors.New("CURRENT environment does not name a TextureEffect")
	}
	var record *NIFRecordRange
	var rig *Rig
	if r.observation != nil {
		record, rig = r.observation.record, r.observation.rig
	} else if r.node.origin != nil {
		record, rig = r.node.record, r.node.origin.rig
	}
	if record == nil || rig == nil || rig.geometry == nil {
		return nil, nil, errors.New("CURRENT environment has no retained source owner")
	}
	state, err := r.texture()
	if err != nil {
		return nil, nil, err
	}
	view := *record
	view.Environment = &state.Value
	view.References = slices.Clone(record.References)
	linked := false
	for index := range view.References {
		if view.References[index].Role == "texture" {
			view.References[index].Value = state.TextureRecord
			linked = true
		}
	}
	if !linked {
		view.References = append(view.References, NIFRawReference{Role: "texture", Value: state.TextureRecord})
	}
	return &view, rig, nil
}

func (r CurrentEffectReference) textureEffectType() (uint32, error) {
	if r.observation != nil {
		value, err := r.observation.TextureEffect()
		return value.Value.Type, err
	}
	tree, object, err := r.retainedOwner()
	if err != nil {
		return 0, err
	}
	payload, err := tree.textureEffectPayload(object)
	if err != nil {
		return 0, err
	}
	return payload.kind, nil
}

func (s *CurrentTree) foldEffectScopesValue(id int, lights CurrentLightScope, binding currentLightBinding, env currentEnvironmentScope, copyState bool) (CurrentLightScope, currentLightBinding, currentEnvironmentScope, error) {
	node := s.nodes[id]
	createdState := false
	var err error
	if node.hasLocalLights {
		inherited := binding
		textureLanes := inherited.hasTextureSlots(env) || inherited.texturePresent
		lights = node.localLights

		binding = currentLightBinding{observed: lights == CurrentLightsEmpty, foldOwner: inherited.foldOwner}
		if textureLanes {

			binding.observed = binding.observed && inherited.observed

			binding.projectedLights, binding.fogMap = inherited.projectedLights, inherited.fogMap
			binding.projected, binding.texturePresent, binding.state = inherited.projected, inherited.texturePresent, inherited.state
		}
		if node.rootSun != nil {
			binding.observed, binding.sun = true, node.rootSun
			if s.IsNode(id) {

				binding, err = cloneCurrentLightBindingState(binding)
				if err != nil {
					return lights, binding, env, err
				}
				createdState = true
			}
		}
	}
	if !s.IsNode(id) {
		return lights, binding, env, nil
	}
	previousState := binding.state
	binding, env, err = s.excludeCurrentEffectState(id, binding, env)
	if err != nil {
		return lights, binding, env, err
	}
	createdState = createdState || binding.state != previousState
	links, err := s.currentNodeEffects(id)
	if err != nil {
		return lights, binding, env, err
	}
	if (len(links) != 0 || len(node.capturedLights) != 0) && (binding.state == nil || copyState && !createdState) {

		binding, err = cloneCurrentLightBindingState(binding)
		if err != nil {
			return lights, binding, env, err
		}
	}

	for _, ref := range links {
		kind, err := ref.kind()
		if err != nil {
			return lights, binding, env, err
		}
		if kind == DynamicTextureEffect {
			selector, err := ref.textureEffectType()
			if err != nil {
				return lights, binding, env, err
			}

			switch selector {
			case 0:
				binding.projectedLights, err = s.insertCurrentEffectList(binding.projectedLights, ref)
			case 1:
				binding.projected, err = s.insertCurrentEffectList(binding.projected, ref)
			case 2:
				env = currentEnvironmentScope{known: true, effect: ref}
			case 3:
				binding.fogMap = ref
			default:
				return lights, binding, env, unsupportedCurrent("CURRENT texture effect state selector %d is unqualified", selector)
			}
			if err != nil {
				return lights, binding, env, err
			}
			binding.texturePresent = true
			continue
		}

		if !ref.lightClass() {
			return lights, binding, env, errors.New("CURRENT effect list contains a non-effect AV")
		}
		binding, err = s.insertCurrentLight(binding, ref)
		if err != nil {
			return lights, binding, env, err
		}
		lights = CurrentLightsUnknown
	}
	for _, capture := range node.capturedLights {
		binding, err = insertCapturedLight(binding, capture)
		if err != nil {
			return lights, binding, env, err
		}
	}
	if binding.observed {
		lights = CurrentLightsEmpty
		if binding.sun != nil {
			lights = CurrentLightsSun
		}
		if len(binding.objects) != 0 || len(binding.captures) != 0 {
			lights = CurrentLightsPresent
		}
	}
	return lights, binding, env, nil
}
