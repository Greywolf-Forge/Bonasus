// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

func (p *Pose) PrivateLights() ([]StaticLightRig, error) {
	walk := p.rig.geometry.Walk
	if len(walk.Roots) == 0 {
		return nil, errors.New("private scene lacks an environment root")
	}
	root := walk.Roots[0].Value
	if root < 0 || int(root) >= len(walk.Records) {
		return nil, errors.New("invalid environment root")
	}
	var out []StaticLightRig
	for _, link := range walk.Records[root].References {
		if !strings.HasPrefix(link.Role, "effect[") || link.Value < 0 {
			continue
		}
		r := walk.Records[link.Value]
		l := r.Light
		if l == nil || r.Type != "NiAmbientLight" && r.Type != "NiDirectionalLight" && r.Type != "NiPointLight" {
			return nil, fmt.Errorf("unbound private scene effect %s", r.Type)
		}
		if !l.Enabled || p.hidden[link.Value] {
			continue
		}
		v := StaticLightRig{Dimmer: l.Dimmer, Enabled: true, Ambient: [3]float32{l.Ambient.X, l.Ambient.Y, l.Ambient.Z}}
		if r.Type == "NiPointLight" {
			pos, err := vertex(p.world[link.Value].t)
			if err != nil {
				return nil, err
			}
			a := l.Attenuation
			if !finite32(a[0]) || !finite32(a[1]) || !finite32(a[2]) || a[0] < 0 || a[1] < 0 || a[2] < 0 || a == [3]float32{} {
				return nil, fmt.Errorf("invalid point attenuation for %s", r.Name)
			}
			v.Point = &MovieLight{Record: int(link.Value), Position: pos, Source: *l}
			v.Diffuse = [3]float32{l.Diffuse.X, l.Diffuse.Y, l.Diffuse.Z}
		}
		if r.Type == "NiDirectionalLight" {
			a := p.world[link.Value].basis
			length := math.Sqrt(a[0]*a[0] + a[3]*a[3] + a[6]*a[6])
			if !(length > 0) {
				return nil, errors.New("singular private light orientation")
			}
			v.Direction = [3]float32{float32(a[0] / length), float32(a[3] / length), float32(a[6] / length)}
			v.Diffuse = [3]float32{l.Diffuse.X, l.Diffuse.Y, l.Diffuse.Z}
		}
		out = append(out, v)
	}
	return out, nil
}

func (p *Pose) PlaceAtOrigin(scale float32) error {
	if e := p.PlaceModel(nil, scale); e != nil {
		return e
	}
	p.placement.zeroOrigin = true
	return nil
}

func (p *Pose) PlacePrivateModel(parent *Pose, scale float32, frame *NIFTransformRaw) error {
	if frame == nil {
		return errors.New("private model has no retained actor transform")
	}

	if err := p.placeModel(parent, scale, CurrentSourceCallerFirstNode); err != nil {
		return err
	}
	p.placement.zeroOrigin, p.placement.frame = true, frame
	return nil
}

func (r *Rig) FirstPlacedGeometry() (*RestShape, error) {
	object := r.FirstGeometry()
	if object < 0 {
		return nil, errors.New("source hierarchy contains no geometry")
	}
	index := int(r.geometry.Walk.Roots[0].Value)
	root := r.geometry.Walk.Records[index]
	if root.Local == nil {
		return nil, errors.New("placed geometry has no root transform")
	}
	pose := r.Instance()
	v := PoseNode{Local: *root.Local, Hidden: root.Flags&1 != 0}
	v.Local.Translation = NIFVec3{}
	if e := pose.Apply(map[int]PoseNode{index: v}); e != nil {
		return nil, e
	}
	for i := range pose.Shapes {
		if int(pose.Shapes[i].Object) == object {
			return &pose.Shapes[i], nil
		}
	}
	return nil, errors.New("source geometry lost its rest shape")
}

func (r *Rig) EmbeddedClocks() []string {
	var kinds []string
	seen := map[string]bool{}
	for _, n := range r.geometry.Walk.Records {
		if strings.HasSuffix(n.Type, "Controller") {
			if !seen[n.Type] {
				kinds = append(kinds, n.Type)
				seen[n.Type] = true
			}
		}
	}
	return kinds
}

func (r *Rig) FirstGeometry() int {
	objects := make(map[int]bool, len(r.shapes))
	for _, s := range r.shapes {
		objects[int(s.Object)] = true
	}
	return r.firstObject(func(i int) bool { return objects[i] })
}

func (r *Rig) firstObject(match func(int) bool) int {
	w := r.geometry.Walk
	if len(w.Roots) == 0 {
		return -1
	}
	return r.firstIn(int(w.Roots[0].Value), match)
}

func (r *Rig) firstIn(root int, match func(int) bool) int {
	w := r.geometry.Walk
	todo := []int{root}
	for len(todo) > 0 {
		last := len(todo) - 1
		i := todo[last]
		todo = todo[:last]
		if i < 0 {
			continue
		}
		if match(i) {
			return i
		}
		refs := w.Records[i].References
		for j := len(refs) - 1; j >= 0; j-- {
			if strings.HasPrefix(refs[j].Role, "child[") && refs[j].Value >= 0 {
				todo = append(todo, int(refs[j].Value))
			}
		}
	}
	return -1
}
