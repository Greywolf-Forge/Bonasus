// SPDX-License-Identifier: MIT

package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/assets"
)

type NIFLight struct {
	Spot                       *[2]float32 `json:",omitempty"`
	Attenuation                [3]float32
	Enabled                    bool
	Dimmer                     float32
	Ambient, Diffuse, Specular NIFVec3
}

func (r *nifRecordReader) readLight() error {
	enabled, err := r.readDynamicEffect()
	if err != nil {
		return err
	}
	light := NIFLight{Enabled: enabled}
	if light.Dimmer, err = readNIFFloat32(r.cursor); err != nil {
		return err
	}
	for _, target := range []*NIFVec3{&light.Ambient, &light.Diffuse, &light.Specular} {
		if *target, err = readNIFVec3(r.cursor); err != nil {
			return err
		}
	}
	r.light = &light
	return nil
}

type StaticLightRig struct {
	AssetRef
	Direction, Ambient, Diffuse, Specular [3]float32
	Point                                 *MovieLight
	Dimmer                                float32
	Enabled                               bool
	DirectionalExclusionsEmpty            bool
}

func StaticLights(c *assets.Catalog, file string) (StaticLightRig, error) {
	data, src, err := sourceBytes(c, file)
	if err != nil {
		return StaticLightRig{}, err
	}
	return decodeStaticLights(data, src)
}

func decodeStaticLights(data []byte, src AssetRef) (StaticLightRig, error) {
	head, e := DecodeNIFContainerHeader(data)
	if e != nil {
		return StaticLightRig{}, e
	}
	walk, e := WalkNIFRecords(data, head)
	if e != nil {
		return StaticLightRig{}, fmt.Errorf("%s: %w", src.Source.Path, e)
	}
	if len(walk.Roots) != 1 || walk.Roots[0].Value < 0 || walk.Records[walk.Roots[0].Value].Type != "NiNode" {
		return StaticLightRig{}, errors.New("lighting asset needs one NiNode root")
	}
	nodes, e := sourceGraph(walk.Records)
	if e != nil {
		return StaticLightRig{}, e
	}
	var out StaticLightRig
	out.AssetRef = src
	ambient, directional := false, false
	for i, r := range walk.Records {
		if r.Local == nil {
			continue
		}
		for _, ref := range r.References {
			if ref.Role == "controller" && ref.Value >= 0 {
				return out, errors.New("animated lights require their controllers")
			}
		}
		if r.Type == "NiNode" {
			if nodes[i].parent == -1 && i != int(walk.Roots[0].Value) {
				return out, errors.New("detached light hierarchy")
			}
			continue
		}
		if r.Light == nil || nodes[i].hidden {
			return out, fmt.Errorf("unsupported object in static lighting asset: %s", r.Type)
		}
		l := r.Light
		var chain []int
		for j := i; j >= 0; j = nodes[j].parent {
			chain = append(chain, j)
		}
		if chain[len(chain)-1] != int(walk.Roots[0].Value) {
			return out, errors.New("detached light hierarchy")
		}
		switch r.Type {
		case "NiAmbientLight":
			if ambient {
				return out, errors.New("multiple ambient lights")
			}
			out.Ambient = [3]float32{l.Ambient.X, l.Ambient.Y, l.Ambient.Z}
			ambient = true
		case "NiDirectionalLight":
			if directional {
				return out, errors.New("multiple directional lights")
			}
			out.Direction = lightDirection(walk.Records, chain)
			out.Diffuse = [3]float32{l.Diffuse.X, l.Diffuse.Y, l.Diffuse.Z}
			out.Specular = [3]float32{l.Specular.X, l.Specular.Y, l.Specular.Z}
			out.Dimmer = l.Dimmer
			out.Enabled = l.Enabled
			out.DirectionalExclusionsEmpty = true
			for _, ref := range r.References {
				if strings.HasPrefix(ref.Role, "affected-node[") {
					out.DirectionalExclusionsEmpty = false
				}
			}
			directional = true
		}
	}
	if !directional || !ambient {
		return out, errors.New("static lighting asset lacks ambient/directional source")
	}
	if math.IsNaN(float64(out.Dimmer)) || math.IsInf(float64(out.Dimmer), 0) {
		return out, errors.New("nonfinite light dimmer")
	}
	for _, v := range [][3]float32{out.Direction, out.Diffuse, out.Ambient, out.Specular} {
		for _, x := range v {
			if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
				return out, errors.New("nonfinite static light source")
			}
		}
	}
	return out, nil
}

func lightDirection(records []NIFRecordRange, chain []int) (direction [3]float32) {

	rot := affine{uniform: 1, basis: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}}
	for k := len(chain) - 1; k >= 0; k-- {
		v := affine{uniform: 1}
		for a, y := range records[chain[k]].Local.Rotation {
			v.basis[a] = float64(y)
		}
		rot = rot.compose(v)
	}
	for axis := range 3 {
		direction[axis] = float32(rot.basis[axis*3])
	}
	return direction
}
