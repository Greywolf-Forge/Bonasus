// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"fmt"
	"math"
	"strings"
)

type PlotPiece struct {
	Attachment  string
	Object      int
	shapeIndex  int
	batchName   string
	Batch       bool
	Static      bool
	selected    map[uint32]bool
	detached    bool
	groundDepth bool
	local       map[string]int32
}

func (p *PlotPiece) Includes(object uint32) bool { return p == nil || p.selected[object] }

func (p *PlotPiece) Material(sh RestShape) RestShape {
	if p == nil || !p.detached {
		return sh
	}
	has := func(s string) bool { _, ok := p.local[s]; return ok }
	if !has("NiAlphaProperty") {
		sh.Alpha = nil
	}
	if !has("NiTexturingProperty") {
		sh.Texturing = nil
		sh.TextureFiles = nil
	}
	if !has("NiMaterialProperty") {
		sh.Material = nil
	}
	if !has("NiSpecularProperty") {
		sh.Specular = nil
	}
	if !has("NiVertexColorProperty") {
		sh.Raster.Vertex = nil
	}
	if !has("NiStencilProperty") {
		sh.Raster.Stencil = nil
	}
	if !has("NiZBufferProperty") {
		sh.Raster.Depth = nil
		if p.groundDepth {
			sh.Raster.Depth = &NIFZBufferPropertyRaw{Flags: 13, TestFunction: 3}
		}
	} else if p.groundDepth && sh.Raster.Depth != nil {
		depth := *sh.Raster.Depth
		depth.Flags &^= 3
		sh.Raster.Depth = &depth
	}
	return sh
}

const (
	PlotShadow    = "PlotShadow"
	PlotBuildings = "PlotBuildings"
	PlotGround    = "PlotGround"
)

func plotCategory(name string) string {
	switch {
	case strings.EqualFold(name, "shadow"):
		return PlotShadow
	case strings.EqualFold(name, "ground"):
		return PlotGround
	case len(name) >= 8 && strings.EqualFold(name[:8], "building"):
		return PlotBuildings
	}
	return ""
}

func (m *PlotModel) PlotPieces(batch, groundDepth, grouped bool) ([]*PlotPiece, string, error) {
	return m.plotPieces(batch, groundDepth, grouped, false)
}

func (m *PlotModel) CurrentPlotPieces(batch, groundDepth, grouped bool) ([]*PlotPiece, string, error) {
	return m.plotPieces(batch, groundDepth, grouped, true)
}

func (m *PlotModel) plotPieces(batch, groundDepth, grouped, current bool) ([]*PlotPiece, string, error) {
	r := m.Body
	controlled := make(map[int]bool)
	if m.Clip != nil && (!current || batch) {
		for _, b := range m.Clip.bindings {
			controlled[b.node] = true
		}
	}
	w := r.geometry.Walk
	if len(w.Roots) != 1 {
		return nil, "plot model requires a single source root", nil
	}
	root := int(w.Roots[0].Value)
	indices := map[int]int{}
	for i, s := range r.shapes {
		indices[int(s.Object)] = i
	}
	body := &PlotPiece{Attachment: PlotBuildings, Object: root, selected: make(map[uint32]bool, len(r.shapes))}
	var rows []*PlotPiece
	var pending string
	type item struct {
		object   int
		category string
		negative bool
		moving   bool
	}
	todo := []item{{object: root}}
	for len(todo) != 0 {
		entry := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		i := entry.object
		if i < 0 || i >= len(w.Records) {
			return nil, "", fmt.Errorf("invalid plot AV child %d", i)
		}
		a := w.Records[i]
		if a.Local == nil {
			return nil, "", fmt.Errorf("plot AV child without transform %d", i)
		}
		entry.negative = entry.negative || a.Local.Scale < 0
		entry.moving = entry.moving || a.BillboardMode != nil || controlled[i]
		name := plotCategory(a.Name)
		shadow := !batch && (entry.category == PlotShadow || (i != root && name == PlotShadow))
		if idx, ok := indices[i]; ok {
			if !batch && !shadow {
				body.selected[uint32(i)] = true
				continue
			}
			if r.skins[idx] != nil || (entry.negative && !grouped) || entry.moving {
				pending = "detached animated, skinned, billboard or reflected geometry"
				break
			}
			attach := entry.category
			if attach == "" {
				attach = name
			}
			if attach == "" {
				attach = PlotBuildings
			}
			if shadow {
				attach = PlotShadow
			}

			if attach == PlotGround && !grouped {
				pending = "ground geometry requires active terrain contour"
				break
			}
			local := make(map[string]int32)
			if e := a.ApplyLocalProperties(w.Records, local); e != nil {
				return nil, "", e
			}
			var assigned string
			if batch && entry.category != "" {
				switch attach {
				case PlotShadow:
					assigned = "Shadow"
				case PlotGround:
					assigned = "Ground"
				case PlotBuildings:
					assigned = "Building"
				}
			}
			rows = append(rows, &PlotPiece{batchName: assigned, Attachment: attach, Object: i, shapeIndex: idx, Batch: batch, Static: true, selected: map[uint32]bool{uint32(i): true}, detached: true, groundDepth: groundDepth && attach == PlotShadow, local: local})
			continue
		}
		if shadow {

			if a.Type != "NiNode" {
				pending = "shadow traversal requires " + a.Type
				break
			}
			entry.category = PlotShadow
		}
		if batch {
			if a.Type != "NiNode" {
				pending = "batch traversal requires " + a.Type
				break
			}
			if entry.category == "" {
				entry.category = name
			}
		}
		for n := len(a.References) - 1; n >= 0; n-- {
			link := a.References[n]
			if link.Value >= 0 && strings.HasPrefix(link.Role, "child[") {
				todo = append(todo, item{int(link.Value), entry.category, entry.negative, entry.moving})
			}
		}
	}
	if pending != "" {
		return nil, pending, nil
	}
	if !batch {
		if len(rows) == 0 {
			return nil, "", nil
		}
		rows = append(rows, body)
	}
	return rows, "", nil
}

func (m *PlotModel) BatchSource(piece *PlotPiece, placement lsystem.DefinitionTransform, precision lsystem.DefinitionPrecision, heights PlotNodeHeights) (RestShape, lsystem.DefinitionTransform, error) {
	var shape RestShape
	var path []int
	rig := m.Body
	for i := piece.Object; i >= 0; i = rig.graph[i].parent {
		path = append(path, i)
	}
	frame := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	for i := len(path) - 1; i >= 0; i-- {
		v := rig.geometry.Walk.Records[path[i]].Local
		local := cityTRS(v)
		var err error
		if i == len(path)-1 {
			local, err = placedBatchRoot(v, placement, precision)
			if err != nil {
				return shape, frame, err
			}
		}
		if z, ok := heights[path[i]]; ok {
			local.Translation[2] = z
		}
		frame, err = lsystem.ComposeInstanceTransform(frame, local, precision)
		if err != nil {
			return shape, frame, err
		}
	}
	frame.Scale = math.Float32frombits(math.Float32bits(frame.Scale) & 0x7fffffff)
	return piece.Material(rig.shapes[piece.shapeIndex]), frame, nil
}
