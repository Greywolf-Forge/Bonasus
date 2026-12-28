package nap

import (
	"bonasusx5/internal/assets"
	"errors"
	"fmt"
	"math"
	"strings"
)

type RiverPart struct {
	source      affine
	VertexColor *VertexColorMode
	Opacity     *ScalarController
	Tracks      []TextureTrack
	RestShape
	Base, Contour, UseSourceZ, CutTree bool
}
type RiverBody struct {
	Spatial *SpatialModel
	AssetRef
	Root        NIFVec3
	Parts       []RiverPart
	Controllers int
}

func LoadRiver(c *assets.Catalog, path string) (*RiverBody, error) {
	return loadGroundNIF(c, path, false)
}

func LoadRoute(c *assets.Catalog, path string) (*RiverBody, error) {
	return loadGroundNIF(c, path, true)
}

func loadGroundNIF(c *assets.Catalog, path string, route bool) (*RiverBody, error) {
	data, src, err := sourceBytes(c, path)
	if err != nil {
		return nil, err
	}
	g, err := DecodeGeometry(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(g.Walk.Roots) == 0 || g.Walk.Roots[0].Value < 0 {
		return nil, errors.New("river NIF has no model root")
	}
	root := g.Walk.Roots[0].Value
	records := g.Walk.Records
	if records[root].Local == nil {
		return nil, errors.New("river NIF root lacks transform")
	}
	rest, err := g.RestShapes(data)
	if err != nil {
		return nil, err
	}
	nodes, err := sourceGraph(records)
	if err != nil {
		return nil, err
	}
	has := func(id int32, tag string) bool {
		if id < 0 {
			return false
		}
		for _, ref := range records[id].References {
			if !strings.HasPrefix(ref.Role, "extra[") || ref.Value < 0 {
				continue
			}
			d := records[ref.Value]
			if d.Type != "NiStringExtraData" || !strings.EqualFold(d.Name, "UserPropBuffer") {
				continue
			}
			for _, token := range strings.Fields(d.ExtraString) {
				if strings.EqualFold(token, tag) {
					return true
				}
			}
		}
		return false
	}
	b := &RiverBody{AssetRef: src, Root: records[root].Local.Translation}
	b.Spatial, err = spatialModel(records, root, rest)
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		if r.TextureMotion != nil {
			it := r.TextureMotion.Interpolator
			if it >= 0 {
				v := records[it].FloatInterpolator
				if v == nil || (v.Data >= 0 && records[v.Data].FloatData == nil) {
					return nil, fmt.Errorf("river %s has unsupported texture interpolator", path)
				}
			}
			b.Controllers++
		}
	}
	for _, shape := range rest {
		id := int32(shape.Object)
		parent := int32(nodes[id].parent)
		tree := id
		for nodes[tree].parent >= 0 {
			tree = int32(nodes[tree].parent)
		}
		if tree != root {
			continue
		}
		part := RiverPart{source: nodes[id].world, RestShape: shape, Base: has(id, "RiverBase"), Contour: has(id, "ContourGeometry"), UseSourceZ: has(id, "ContourGeometryUseZ"), CutTree: has(id, "CutTree") || has(parent, "CutTree")}
		if route {
			part.Contour = true
			if v, ok := nodes[id].props["NiVertexColorProperty"]; ok {
				part.VertexColor = records[v].VertexColor
			}
			if shape.Texturing != nil {
				part.Tracks, err = shape.TextureTracks(records, false)
				if err != nil {
					return nil, err
				}
			}
			part.Opacity, err = materialOpacity(shape.materialID, records)
			if err != nil {
				return nil, err
			}
		} else if part.Contour && !part.Base && !part.CutTree {
			part.Tracks, err = shape.TextureTracks(records, true)
			if err != nil {
				return nil, err
			}
		}
		b.Parts = append(b.Parts, part)
	}
	return b, nil
}

func (p *RiverPart) VertexLight(i, q int, s StaticLightRig) ([4]float32, error) {
	light := p.OverlayLighting(q, s)
	return light.RiverVertex(i)
}

func (light *OverlayLighting) RiverVertex(i int) ([4]float32, error) {
	p, q, s := light.part, light.quarter, &light.sun
	var color [4]float32
	if q < 0 || q > 3 || i < 0 || i >= len(p.Data.Normals) {
		return color, errors.New("missing river source normal")
	}
	if e := light.prepare(); e != nil {
		return color, e
	}
	a := &light.inverse
	L := [3]float64{-float64(s.Direction[0]), -float64(s.Direction[1]), -float64(s.Direction[2])}
	if p.Base {
		if i >= len(p.Data.Tangents) || i >= len(p.Data.Bitangents) {
			return color, errors.New("river base tangent frame missing")
		}
		var l [3]float64
		for j := range 3 {
			l[j] = a[j*3]*L[0] + a[j*3+1]*L[1] + a[j*3+2]*L[2]
		}
		for j, v := range [3]NIFVec3{p.Data.Tangents[i], p.Data.Bitangents[i], p.Data.Normals[i]} {
			color[j] = float32(.5*(float64(v.X)*l[0]+float64(v.Y)*l[1]+float64(v.Z)*l[2]) + .5)
		}
		color[3] = 1
		return color, nil
	}
	if i >= len(p.Data.VertexColors) {
		return color, errors.New("river wisps vertex colors missing")
	}
	v := p.Data.Normals[i]
	var n [3]float64
	for j := range 3 {
		n[j] = a[j]*float64(v.X) + a[j+3]*float64(v.Y) + a[j+6]*float64(v.Z)
	}
	norm := func(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }
	if light.scale < .99 || light.scale > 1.01 {
		nn := norm(n)
		if nn == 0 {
			return color, errors.New("zero river wisp normal")
		}
		for j := range n {
			n[j] /= nn
		}
	}
	raw := p.Data.VertexColors[i]
	color[3] = raw.W
	if !s.Enabled || s.Dimmer < .01 {
		return color, nil
	}
	ln := norm(L)
	if ln == 0 {
		return color, errors.New("zero river sun direction")
	}
	lam := max(0, (n[0]*L[0]+n[1]*L[1]+n[2]*L[2])/ln)
	for j, c := range [3]float32{raw.X, raw.Y, raw.Z} {
		color[j] = float32(min(1, max(0, float64(c)*(float64(s.Ambient[j]*s.Dimmer)+lam*float64(s.Diffuse[j]*s.Dimmer)))))
	}
	return color, nil
}
