//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"fmt"
	"math"
	"strings"
)

func currentUnitLightBank(in currentRigidDrawOperands) (nap.CurrentBoundLight, []nap.CurrentBoundLight, currentRigidLightlessObservation, error) {
	var empty currentRigidLightlessObservation
	if in == nil {
		return nap.CurrentBoundLight{}, nil, empty, unboundCurrentUnitRigid("missing light operands")
	}
	lights, err := in.LightBindings()
	if err != nil {
		return nap.CurrentBoundLight{}, nil, empty, err
	}
	if len(lights) == 0 {
		obs, e := observeCurrentRigidLightlessOperands(in)
		return nap.CurrentBoundLight{}, nil, obs, e
	}
	lights, err = admitCurrentModelLights(lights)
	if err != nil {
		return nap.CurrentBoundLight{}, nil, empty, err
	}
	return lights[0], lights[1:], empty, nil
}

func admitCurrentModelLights(lights []nap.CurrentBoundLight) ([]nap.CurrentBoundLight, error) {

	var active []nap.CurrentBoundLight
	for i, light := range lights {
		if light.Kind == nap.DynamicPointLight && light.State.Value.Dimmer == 0 {
			if err := light.Admit(); err != nil {
				return nil, err
			}
			if active == nil {
				active = make([]nap.CurrentBoundLight, i, len(lights))
				copy(active, lights[:i])
			}
			continue
		}
		if active != nil {
			active = append(active, light)
		}
		if light.Kind != nap.DynamicDirectionalLight && light.Kind != nap.DynamicAmbientLight {
			return nil, unboundCurrentUnitRigid(fmt.Sprintf("rig light %s of %d object=%d external=%v state=%+v", light.Kind, len(lights), light.Object, light.External, light.State))
		}
		if err := light.Admit(); err != nil {
			return nil, err
		}
	}
	if active != nil {
		if len(active) == 0 {
			return nil, unboundCurrentUnitRigid("point-only bank requires a positional receiver")
		}
		lights = active
	}
	return lights, nil
}

func (cache *shaderTextCache) lightBank(code string, count int) string {
	if count == 0 {
		return code
	}

	text, _ := cache.emit(shaderTextKey{stage: lightBankText, source: code, lights: count}, func() (string, error) {
		return extendUnitLighting(code, count), nil
	})
	return text
}

func extendUnitLighting(code string, count int) string {
	return extendModelLighting(code, count, false, nil)
}

func privateModelLights(in currentSunDrawOperands, sun nap.CurrentEffectProvenance) (nap.CurrentBoundLight, []nap.CurrentBoundLight, bool, error) {
	lights, err := in.LightBindings()
	if err != nil {
		return nap.CurrentBoundLight{}, nil, false, err
	}
	if len(lights) == 0 {
		return nap.CurrentBoundLight{}, nil, false, unboundCurrentUnitRigid("empty private light bank")
	}
	if !sun.IsNull() {
		if _, err := currentOrdinarySingleSun(lights[:1], sun); err != nil {
			return nap.CurrentBoundLight{}, nil, false, err
		}
	}
	points := false
	for _, light := range lights {
		if err := light.Admit(); err != nil {
			return nap.CurrentBoundLight{}, nil, false, err
		}
		switch light.Kind {
		case nap.DynamicAmbientLight, nap.DynamicDirectionalLight:
		case nap.DynamicPointLight:
			if light.External || light.Object < 0 {
				return nap.CurrentBoundLight{}, nil, false, unboundCurrentUnitRigid("private point requires a local light")
			}
			points = true
		default:
			return nap.CurrentBoundLight{}, nil, false, unboundCurrentUnitRigid("unsupported private model light " + string(light.Kind))
		}
	}
	return lights[0], lights[1:], points, nil
}

func extendModelLighting(code string, count int, firstPoint bool, positional []nap.CurrentBoundLight) string {
	if (count == 0 && !firstPoint) || !strings.Contains(code, "uniform vec3 current_light_direction;") {
		return code
	}
	var decl, body strings.Builder
	if firstPoint || positional != nil {

		code = strings.Replace(code, "vec4 current_primary(vec3 source_normal,", "vec4 current_primary(vec3 model_pos,vec3 source_normal,", 1)
		for _, call := range []string{"current_primary(CUSTOM0.xyz,CUSTOM3)", currentParticlePrimaryCall} {
			withPosition := strings.Replace(call, "current_primary(", "current_primary((MODEL_MATRIX*vec4(VERTEX,1.0)).xyz,", 1)
			code = strings.Replace(code, call, withPosition, 1)
		}
		body.WriteString("vec3 source_pos=vec3(model_pos.x,-model_pos.z,model_pos.y);\n")
	}
	emitPoint := func(position, attenuation, ambient, diffuse string) {
		fmt.Fprintf(&decl, "uniform vec3 %s;\n", attenuation)
		fmt.Fprintf(&body, "{vec3 delta=%s-source_pos;float d=length(delta);if(d<=1.8446743e19){float incidence=d>0.0?max(0.0,dot(n,delta/d)):0.0;vec3 att=%s;light+=((current_vertex_diffuse ? vertex_rgba.rgb : current_ambient)*%s+(current_vertex_diffuse ? vertex_rgba.rgb : current_diffuse)*%s*incidence)/(att.x+att.y*d+att.z*d*d);}}\n", position, attenuation, ambient, diffuse)
	}
	if firstPoint {
		code = strings.Replace(code, currentPrimaryLight, "    vec3 light=vec3(0.0);\n", 1)
		decl.WriteString("uniform vec3 current_light_position;\n")
		emitPoint("current_light_position", "current_light_attenuation", "current_light_ambient", "current_light_diffuse")
	}
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&decl, "uniform vec3 unit_dir_%d; uniform vec3 unit_amb_%d; uniform vec3 unit_dif_%d;\n", i, i, i)
		if positional != nil && positional[i-1].Kind == nap.DynamicPointLight {
			suffix := fmt.Sprintf("_%d", i)
			emitPoint("unit_dir"+suffix, "unit_attenuation"+suffix, "unit_amb"+suffix, "unit_dif"+suffix)
		} else {
			fmt.Fprintf(&body, "light += (current_vertex_diffuse ? vertex_rgba.rgb : current_ambient)*unit_amb_%[1]d + (current_vertex_diffuse ? vertex_rgba.rgb : current_diffuse)*unit_dif_%[1]d*max(0.0,dot(n,unit_dir_%[1]d));\n", i)
		}
	}
	if strings.Contains(code, currentSpecularLighting) {
		code = extendModelSecondary(code, &decl, count, firstPoint, positional)
	}
	code = strings.Replace(code, "uniform vec3 current_light_direction;", decl.String()+"uniform vec3 current_light_direction;", 1)
	return strings.Replace(code, "vec3 primary=clamp(current_emissive+light", body.String()+"vec3 primary=clamp(current_emissive+light", 1)
}

func extendModelSecondary(code string, decl *strings.Builder, count int, firstPoint bool, positional []nap.CurrentBoundLight) string {
	var secondary strings.Builder
	secondary.WriteString(currentSpecularUniforms + "vec3 current_secondary(vec3 model_pos,vec3 source_normal, vec4 vertex_rgba, vec3 render_delta) {" + currentSecondaryInputs)
	secondary.WriteString("vec3 source_pos=vec3(model_pos.x,-model_pos.z,model_pos.y);vec3 highlights=vec3(0.0);\n")
	for i := 0; i <= count; i++ {
		dir, att, spec := "current_light_direction", "current_light_attenuation", "current_light_specular"
		point := firstPoint
		if i > 0 {
			suffix := fmt.Sprintf("_%d", i)
			dir, att, spec = "unit_dir"+suffix, "unit_attenuation"+suffix, "unit_spec"+suffix
			fmt.Fprintf(decl, "uniform vec3 %s;\n", spec)
			point = positional != nil && positional[i-1].Kind == nap.DynamicPointLight
		} else if point {
			dir = "current_light_position"
		}
		if point {
			fmt.Fprintf(&secondary, "{vec3 delta=%s-source_pos;float d=length(delta);if(d>0.0&&d<=1.8446743e19){vec3 att=%s;highlights+=current_highlight(n,view_dir,delta/d,%s)/(att.x+att.y*d+att.z*d*d);}}\n", dir, att, spec)
		} else {
			fmt.Fprintf(&secondary, "highlights+=current_highlight(n,view_dir,%s,%s);\n", dir, spec)
		}
	}
	secondary.WriteString("return clamp(coefficient*highlights,vec3(0.0),vec3(1.0));}\n")
	code = strings.Replace(code, currentSpecularLighting, secondary.String(), 1)
	return strings.Replace(code, "current_secondary(CUSTOM0.xyz,CUSTOM3,", "current_secondary((MODEL_MATRIX*vec4(VERTEX,1.0)).xyz,CUSTOM0.xyz,CUSTOM3,", 1)
}

func (part *spatialPart) publishPoint(s *scene, owner *nap.CurrentTree, b nap.CurrentBoundLight, parameter string) ([3]float32, error) {
	if owner == nil || b.External || b.Object < 0 {
		return [3]float32{}, unboundCurrentUnitRigid("point light lost its local SOURCE owner")
	}
	world, err := owner.World(b.Object)
	if err != nil {
		return [3]float32{}, err
	}
	d, att := world.Translation, b.State.Value.Attenuation
	for i, v := range att {
		if math.IsNaN(float64(d[i])) || math.IsInf(float64(d[i]), 0) || !(v >= 0) || math.IsInf(float64(v), 0) || (i == 0 && v == 0) {
			return [3]float32{}, unboundCurrentUnitRigid("invalid or singular point light position or attenuation")
		}
	}
	part.currentParameter(s, parameter, vec3{att[0], att[1], att[2]})
	return d, s.err
}

func (part *spatialPart) publishUnitLightBank(w *Window, lights []nap.CurrentBoundLight, pointOwner *nap.CurrentTree) error {
	s := scene{w: w}
	for i, b := range lights {
		if err := b.Admit(); err != nil {
			return err
		}
		l, err := part.currentLight.fixedFunctionBoundLight(b)
		if err != nil {
			return err
		}
		var d [3]float32
		if b.Kind == nap.DynamicPointLight {
			d, err = part.publishPoint(&s, pointOwner, b, fmt.Sprintf("unit_attenuation_%d", i+1))
			if err != nil {
				return err
			}
		} else {
			d, err = incomingRigidLight(b.Kind, l)
			if err != nil {
				return err
			}
		}
		a, f, spec := l.Ambient, l.Diffuse, l.Specular
		if !l.Enabled {
			a, f, spec = [3]float32{}, [3]float32{}, [3]float32{}
		}

		if part.currentLight.specularProgram {
			part.currentParameter(&s, fmt.Sprintf("unit_spec_%d", i+1), vec3{spec[0], spec[1], spec[2]})
			if s.err != nil {
				return s.err
			}
		}

		var slot *rigidLightUniforms
		if history := part.rigidUniforms; history != nil {
			if i == len(history.lights) {
				history.lights = append(history.lights, rigidLightUniforms{})
			}
			slot = &history.lights[i]
			if slot.matches(d, a, f) {
				continue
			}
			slot.valid = false
		}
		part.currentParameter(&s, fmt.Sprintf("unit_dir_%d", i+1), vec3{d[0], d[1], d[2]})
		part.currentParameter(&s, fmt.Sprintf("unit_amb_%d", i+1), vec3{a[0], a[1], a[2]})
		part.currentParameter(&s, fmt.Sprintf("unit_dif_%d", i+1), vec3{f[0], f[1], f[2]})
		if s.err == nil && slot != nil {
			*slot = rigidLightUniforms{valid: true, direction: d, ambient: a, diffuse: f}
		}
		if s.err != nil {
			return s.err
		}
	}
	return nil
}

func (current *currentRigidLight) fixedFunctionBoundLight(b nap.CurrentBoundLight) (nap.FixedFunctionSun, error) {
	v := b.State
	if b.Kind == nap.DynamicAmbientLight {
		v.Direction = nap.NIFVec3{}
		v.Value.Diffuse = nap.NIFVec3{}
		v.Value.Specular = nap.NIFVec3{}
	}
	return current.fixedFunctionSun(v)
}

func incomingRigidLight(kind nap.DynamicEffectKind, l nap.FixedFunctionSun) ([3]float32, error) {
	if kind == nap.DynamicAmbientLight {
		return [3]float32{}, nil
	}
	return l.IncomingDirection()
}

func (w *Window) privatePointProgram(code string, first nap.CurrentBoundLight, lights []nap.CurrentBoundLight) (string, error) {
	if !strings.Contains(code, currentPrimaryLight) ||
		(!strings.Contains(code, "current_primary(CUSTOM0.xyz,CUSTOM3)") && !strings.Contains(code, currentParticlePrimaryCall) && !strings.Contains(code, specularSecondaryVertex)) ||
		!strings.Contains(code, "vec4 current_primary(vec3 source_normal,") || !strings.Contains(code, "vec3 primary=clamp(current_emissive+light") {
		return "", unboundCurrentUnitRigid("point light requires the ordinary primary vertex program")
	}
	code = extendModelLighting(code, len(lights), first.Kind == nap.DynamicPointLight, lights)
	return code, w.checkSpatialMaterialBudget(code)
}
