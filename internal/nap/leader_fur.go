// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/assets"
)

type LeaderFur struct {
	pose              *Pose
	index             int
	ring              [][2]float32
	Position, Diffuse [3]NIFVec3
}

func (pass *LeaderPass) Fur(ordinal int, issuer *EffectIssuer, mounted *assets.EffectLibrary) (*LeaderFur, error) {
	if ordinal < 0 || ordinal >= len(pass.Shapes) {
		return nil, errors.New("shape outside portrait draw")
	}
	i := pass.Shapes[ordinal]
	s := &pass.pose.Shapes[i]
	if s.Shader != "TTorusFur" || s.Bones != 0 || len(s.Positions) == 0 || len(s.Positions) != len(s.Data.Vertices) || s.Texturing == nil || len(s.Texturing.Textures) == 0 {
		return nil, errors.New("invalid rigid fur shape")
	}
	base := s.Texturing.Textures[0]
	if !base.Enabled || base.UVSet != 0 || len(s.Data.UVSets) == 0 || len(s.Data.UVSets[0]) != len(s.Positions) {
		return nil, errors.New("fur requires BASE and TEXCOORD0")
	}
	group, err := issuer.mountedShaderGroup(mounted, s.Shader)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, errors.New("missing fur shader group")
	}
	t, err := group.sceneTechnique(uint32(s.ShaderImplementation), func(t *CurrentShaderTechnique) (bool, error) {
		src := t.Source()
		return src.EffectSHA256 == "07a88510148d3845c8c901849c5e6ad04fb1748cd70b7ba4f302f1039b44ce27" && src.Technique == s.Shader && src.Implementation == 0 && t.PassCount() == 1, nil
	})
	if err != nil {
		return nil, err
	}
	radius, err := furRadius(t)
	if err != nil {
		return nil, err
	}
	f := &LeaderFur{pose: pass.pose, index: i, ring: make([][2]float32, len(s.Positions))}
	for j := range f.Position {
		f.Position[j], err = pass.lightVector(t, fmt.Sprintf("f3LightPos%d", j+1))
		if err != nil {
			return nil, err
		}
		f.Diffuse[j], err = pass.lightVector(t, fmt.Sprintf("f3DiffuseColor%d", j+1))
		if err != nil {
			return nil, err
		}
	}
	for j, v := range s.Data.Vertices {
		xy := furRing(v.X, v.Y, radius)
		if !finite32(xy[0]) || !finite32(xy[1]) {
			return nil, fmt.Errorf("undefined fur ring at vertex %d", j)
		}
		f.ring[j] = xy
	}
	return f, nil
}

func (pass *LeaderPass) lightVector(t *CurrentShaderTechnique, name string) (NIFVec3, error) {
	if v, ok := pass.lights[name]; ok {
		return v, nil
	}
	if t == nil || t.factory == nil {
		return NIFVec3{}, fmt.Errorf("no shader factory for portrait light %s", name)
	}
	words, err := t.factory.globals[name].vector()
	if err != nil {
		return NIFVec3{}, fmt.Errorf("portrait light %s: %w", name, err)
	}
	v := NIFVec3{math.Float32frombits(words[0]), math.Float32frombits(words[1]), math.Float32frombits(words[2])}
	if !finite32(v.X) || !finite32(v.Y) || !finite32(v.Z) {
		return NIFVec3{}, fmt.Errorf("nonfinite portrait light %s", name)
	}
	return v, nil
}

func furRadius(t *CurrentShaderTechnique) (float32, error) {
	fx, _ := t.Compiled()
	for _, p := range fx.Parameters {
		if p.Name != "f2RadiusParam" {
			continue
		}
		kind, words := fx.Types[p.TypeID], fx.Values[p.ValueID].Words
		if kind.Semantic != "GLOBAL" || kind.TypeName != "float" || kind.ClassName != "vector" || kind.Columns != 2 || len(words) != 2 {
			break
		}
		if r := math.Float32frombits(words[0]); finite32(r) {
			return r, nil
		}
	}
	return 0, errors.New("fur lacks a finite f2RadiusParam")
}

func furRing(x, y, r float32) [2]float32 {
	ax, ay := float32(math.Abs(float64(x))), float32(math.Abs(float64(y)))
	ratio := min(ax, ay) * (1 / max(ax, ay))
	q := ratio * ratio
	a := ratio * ((((.0208350997*q-.0851330012)*q+.180141002)*q-.330299497)*q + .999866009)
	if ay < ax {
		a = 1.57079637 - a
	}
	if y < 0 {
		a -= 3.14159274
	}
	if min(x, y) < 0 && max(x, y) >= 0 {
		a = -a
	}
	channel := func(offset float32) float32 {
		f := a*.159154937 + offset
		v := (f-float32(math.Floor(float64(f))))*6.28318548 - 3.14159274
		t := v * v
		return r * (((((-2.52398507e-7*t+2.47609005e-5)*t-.00138883968)*t+.0416666418)*t-.5)*t + 1)
	}
	return [2]float32{channel(.25), channel(.5)}
}

func (f *LeaderFur) Directions(out [][3]float32) error {
	s := &f.pose.Shapes[f.index]
	if len(out) != len(f.ring) || len(s.Data.Vertices) != len(f.ring) {
		return errors.New("fur vertex count changed")
	}
	m := f.pose.world[s.Object].basis
	for i, v := range s.Data.Vertices {
		x, y := f.ring[i][0], f.ring[i][1]
		out[i] = [3]float32{v.X - (float32(m[0])*x + float32(m[1])*y), v.Y - (float32(m[3])*x + float32(m[4])*y), v.Z - (float32(m[6])*x + float32(m[7])*y)}
	}
	return nil
}
