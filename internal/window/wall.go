//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
#include "scene.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"math"
	"unsafe"
)

type WallLineReport struct {
	SDKDraws                                                                         int
	AppliedHeight                                                                    float32
	Parent, Shadow                                                                   uint64
	Batches, Parts, ParentVertices, ParentTriangles, ShadowVertices, ShadowTriangles int
	Segment, Post                                                                    nap.AssetRef
	Texture, ShadowTexture                                                           SceneTexture
}
type WallGroupReport struct {
	Serial      uint64
	Owner, City int32
	Phase       uint32
	Height      float32
	Lines       []WallLineReport
}
type wallNodes struct {
	height, lowZ, highZ      float32
	parent, shadow           nodeRef
	parentParts, shadowParts spatialFigure
	report                   WallLineReport
}

func (n *wallNodes) close(w *Window) {
	n.shadowParts.release(nil, false)
	if w != nil && n.shadow != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(n.shadow))
	}
	n.parentParts.release(nil, false)
	if w != nil && n.parent != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(n.parent))
	}
}
func wallUV(sh *nap.RestShape, uv [][2]float32) {
	v := make([]nap.NIFVec2, len(uv))
	for i, p := range uv {
		v[i] = nap.NIFVec2{X: p[0], Y: p[1]}
	}
	sh.Data.UVSets = [][]nap.NIFVec2{v}
}
func wallPoints(vertices [][3]float32) [][3]float32 {
	v := make([][3]float32, len(vertices))
	for i, p := range vertices {
		v[i] = [3]float32{p[0], p[2], -p[1]}
	}
	return v
}
func wallColor(normals [][3]float32, light nap.StaticLightRig, m *nap.NIFMaterialPropertyRaw) [][4]byte {
	rgb := func(v nap.NIFVec3) [3]float32 { return [3]float32{v.X, v.Y, v.Z} }
	mats := m
	if mats == nil {
		mats = &nap.NIFMaterialPropertyRaw{Ambient: nap.NIFVec3{X: 1, Y: 1, Z: 1}, Diffuse: nap.NIFVec3{X: 1, Y: 1, Z: 1}, Alpha: 1}
	}
	ambient, diffuse, emissive := rgb(mats.Ambient), rgb(mats.Diffuse), rgb(mats.Emissive)
	out := make([][4]byte, len(normals))
	channel := func(x float32) byte { return byte(math.Round(float64(min(max(x, 0), 1)) * 255)) }
	for i, n := range normals {
		d := max(float32(0), -(n[0]*light.Direction[0] + n[1]*light.Direction[1] + n[2]*light.Direction[2]))
		for k := range 3 {
			out[i][k] = channel(emissive[k] + ambient[k]*light.Ambient[k] + diffuse[k]*light.Diffuse[k]*d*light.Dimmer)
		}
		out[i][3] = channel(mats.Alpha)
	}
	return out
}
func (l *Land) newWallLine(body terrain.WallBody) (nodes *wallNodes, err error) {
	s := scene{w: l.window}
	n := new(wallNodes)
	defer func() {
		if err != nil {
			n.close(l.window)
		}
	}()
	n.report.Parent, n.report.Shadow, n.report.SDKDraws = body.Parent, body.Shadow, body.SDKDraws

	n.shadow = s.add(l.units.port, "Node3D")
	n.shadowParts.parts = make([]spatialPart, 1)
	beam := &body.Beam
	part := &n.shadowParts.parts[0]
	part.points = wallPoints(beam.Vertices)
	part.indices = beam.Indices
	white := nap.NIFVec3{X: 1, Y: 1, Z: 1}
	sh := nap.RestShape{TextureFiles: []string{body.Art.Shadow}, Texturing: &nap.NIFTexturingPropertyRaw{ApplyMode: 2, Textures: []nap.NIFTextureDescriptorRaw{{Enabled: true, Filter: 1, Clamp: 3}}}, Alpha: &nap.NIFAlphaPropertyRaw{Flags: 0xed}, Material: &nap.NIFMaterialPropertyRaw{Ambient: nap.NIFVec3{X: .5, Y: .5, Z: .5}, Diffuse: white, Specular: white, Emissive: white, Alpha: 1, Glossiness: 4}}
	wallUV(&sh, beam.UV)

	code, slot, e := spatialShader(&sh, [3]float32{}, "cull_disabled", spatialMaterial)
	if e != nil {
		return nil, e
	}
	texture, e := l.window.loadSourceTexture(body.Art.Shadow)
	if e != nil {
		return nil, e
	}
	if e = l.createSpatialPartUnder(n.shadow, &sh, part, texture, tileShader(code, l.units.fogWidth, l.units.fogHeight, false), slot); e != nil {
		return nil, e
	}
	n.report.ShadowTexture = texture.info
	n.report.ShadowVertices = len(beam.Vertices)
	n.report.ShadowTriangles = len(beam.Indices) / 3
	n.parent = s.add(l.units.port, "Node3D")
	prototype, sun := body.Art.Prototype, body.Art.Light
	if prototype == nil {
		return nil, errors.New("Great Wall lacks the selected source geometry")
	}
	n.report.Segment, n.report.Post = body.Art.SegmentRef, body.Art.PostRef
	n.parentParts.parts = make([]spatialPart, len(body.Batches))
	for i, batch := range body.Batches {
		sh := *prototype
		wallUV(&sh, batch.UV)
		sh.Hidden = false
		p := &n.parentParts.parts[i]
		p.points = wallPoints(batch.Vertices)
		for _, v := range batch.Vertices {
			n.lowZ = min(n.lowZ, v[2])
			n.highZ = max(n.highZ, v[2])
		}
		p.indices = batch.Indices
		p.colors = wallColor(batch.Normals, sun, sh.Material)
		if sh.Material != nil {
			m := *sh.Material
			m.Diffuse = white
			sh.Material = &m
		}
		code, slot, e = spatialShader(&sh, [3]float32{}, "cull_disabled", spatialVertex)
		if e != nil {
			return nil, e
		}
		texture, e = l.window.loadModelTexture(body.Art.SegmentRef.Source.Path, sh.TextureFiles[slot])
		if e != nil {
			return nil, e
		}
		if e = l.createSpatialPartUnder(n.parent, &sh, p, texture, mapSpatialShader(code, l.units.fogWidth, l.units.fogHeight, false, true), slot); e != nil {
			return nil, e
		}
		n.report.ParentVertices += len(batch.Vertices)
		n.report.ParentTriangles += len(batch.Indices) / 3
		n.report.Parts += len(batch.Circles)
		n.report.Texture = texture.info
		n.report.Batches++
	}
	if s.err != nil {
		return nil, s.err
	}
	return n, nil
}
func (l *Land) drawWalls(world *terrain.Surface, mask presentation.RenderMask, fogChanged bool) error {
	u := l.units
	groups := world.Walls().Groups
	if len(groups) == 0 && len(u.walls) == 0 {
		u.wallGroups = nil
		l.report.Walls = nil
		return nil
	}

	if !fogChanged && mask == u.wallMask && len(groups) > 0 && len(groups) == len(u.wallGroups) && len(l.report.Walls) == len(groups) && &groups[0] == &u.wallGroups[0] {
		return nil
	}
	if u.walls == nil {
		u.walls = make(map[uint64]*wallNodes)
	}
	u.wallGroups = groups
	u.wallMask = mask
	seen := make(map[uint64]bool)
	l.report.Walls = make([]WallGroupReport, 0, len(groups))
	var fog *currentMapFogState
	for _, group := range groups {
		r := WallGroupReport{Serial: group.Serial, Owner: group.Owner, City: group.City}
		for _, body := range group.Lines {
			n := u.walls[body.Parent]
			fresh := n == nil
			if fresh {
				var e error
				n, e = l.newWallLine(body)
				if e != nil {
					return e
				}
				u.walls[body.Parent] = n
			}
			seen[body.Parent] = true
			r.Lines = append(r.Lines, n.report)
			for _, parts := range [][]spatialPart{n.shadowParts.parts, n.parentParts.parts} {
				for i := range parts {

					if fog == nil {
						var err error
						fog, err = l.prepareMapFog(world)
						if err != nil {
							return err
						}
					}
					if err := l.bindSpatialMapFog(&parts[i], fog, fog.frame); err != nil {
						return err
					}
				}
			}
		}
		l.report.Walls = append(l.report.Walls, r)
	}
	for k, n := range u.walls {
		if !seen[k] {
			n.close(l.window)
			delete(u.walls, k)
		}
	}
	return l.wallFrame(0, false)
}
func (l *Land) AdvanceWalls(delta float32) error {
	if l.units == nil || len(l.units.wallGroups) == 0 {
		return nil
	}
	low, high := l.units.minY, l.units.maxY
	if err := l.wallFrame(delta, true); err != nil {
		return err
	}
	if low != l.units.minY || high != l.units.maxY {
		return l.updateUnitCamera()
	}
	return nil
}
func (l *Land) wallFrame(delta float32, advance bool) error {
	u := l.units
	s := scene{w: l.window}
	size := l.source.Fog().Size()

	for i := len(u.wallGroups) - 1; i >= 0; i-- {
		group := u.wallGroups[i]
		m := group.Clock.Read()
		changed := false
		if advance {
			var e error
			m, changed, e = group.Clock.Advance(delta)
			if e != nil {
				return e
			}
		}
		if i < len(l.report.Walls) {
			l.report.Walls[i].Phase = m.Phase
			l.report.Walls[i].Height = m.Height
		}
		for index, body := range group.Lines {
			n := u.walls[body.Parent]
			if n == nil {
				continue
			}
			if m.Phase == presentation.WallRetired {
				n.close(l.window)
				delete(u.walls, body.Parent)
				continue
			}
			if advance && !changed {
				continue
			}

			if advance && changed {
				n.height = m.Height
				n.report.AppliedHeight = m.Height
			}
			if i < len(l.report.Walls) && index < len(l.report.Walls[i].Lines) {
				l.report.Walls[i].Lines[index].AppliedHeight = n.height
			}
			scale := 1 / body.Art.PlotSize
			u.minY = min(u.minY, (n.height+n.lowZ)*scale)
			u.maxY = max(u.maxY, (n.height+n.highZ)*scale)
			at := vec3{float32(size.X) * .5, n.height * scale, float32(size.Y) * .5}
			for _, node := range []nodeRef{n.shadow, n.parent} {
				s.set(node, "set_position", at)
				if !advance {
					s.set(node, "set_scale", vec3{scale, scale, scale})
				}
			}
			if !advance {
				s.set(n.parent, "set_visible", u.wallMask.Shows(presentation.RenderWallParent))
				s.set(n.shadow, "set_visible", u.wallMask.Shows(presentation.RenderWallShadow))
			}
		}
	}
	return s.err
}
