//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type plotBatchMeshes struct {
	fog         mapFogSource
	mapShifts   []vec3
	source      []*terrain.PlotBatch
	omitted     []bool
	figure      spatialFigure
	lowZ, highZ float32
	reports     []PlotBatchReport
}
type PlotBatchReport struct {
	Owner                        uint64
	Attachment, Group, Prototype string
	Inputs, Vertices, Triangles  int
	Texture                      SceneTexture
}

func (l *Land) drawPlotBatches(world *terrain.Surface, n *plotNodes, b *terrain.PlotBody, batches []*terrain.PlotBatch, fogChanged bool) error {
	if slices.Equal(n.joined.source, batches) {
		n.joined.fog = mapFogSourceOf(world)
		if len(n.joined.mapShifts) != len(n.joined.figure.parts) {
			return errors.New("Plot joined fog lost its native instance frames")
		}
		for i := range n.joined.figure.parts {
			if n.joined.figure.parts[i].mesh == nil {
				continue
			}
			shift := n.joined.mapShifts[i]
			if err := l.bindModelMapFog(&n.joined.figure.parts[i], n.joined.fog, [3]float32{shift.X, shift.Y, shift.Z}); err != nil {
				return err
			}
		}
		return nil
	}
	fresh := plotBatchMeshes{source: slices.Clone(batches), fog: mapFogSourceOf(world), mapShifts: make([]vec3, len(batches)), omitted: make([]bool, len(batches))}
	fresh.figure.parts = make([]spatialPart, len(batches))
	for i, batch := range batches {
		report, err := l.attachPlotBatch(fresh.fog, &fresh.figure.parts[i], n, b, batch)
		if err != nil {
			err = fmt.Errorf("plot (%d,%d) %s/%s: %w", b.At.X, b.At.Y, batch.Attachment, batch.Group, err)

			var limitation *materialLimitation
			if !errors.As(err, &limitation) || fresh.figure.parts[i].node != nil {
				fresh.figure.release(l.window, true)
				return err
			}
			fresh.omitted[i] = true
			fmt.Fprintln(os.Stderr, "Incomplete Plot draw:", err)
			continue
		}
		for _, v := range batch.Vertices {
			fresh.lowZ = min(fresh.lowZ, v[2])
			fresh.highZ = max(fresh.highZ, v[2])
		}
		fresh.reports = append(fresh.reports, report)
	}
	n.joined.figure.release(l.window, true)
	n.joined = fresh
	return nil
}

func (l *Land) attachPlotBatch(fog mapFogSource, part *spatialPart, n *plotNodes, body *terrain.PlotBody, batch *terrain.PlotBatch) (PlotBatchReport, error) {
	report := PlotBatchReport{Owner: body.Serial, Attachment: batch.Attachment, Group: batch.Group, Prototype: batch.Prototype, Inputs: batch.Inputs, Vertices: len(batch.Vertices), Triangles: len(batch.Indices) / 3}
	parent := n.buildings
	part.bodyClass = body.ParentClass
	switch batch.Attachment {
	case nap.PlotShadow:
		parent = n.shadow
	case nap.PlotGround:
		parent = n.ground
		part.bodyClass = body.GroundClass
		report.Owner = body.Ground
	case nap.PlotBuildings:
	default:
		return report, fmt.Errorf("unknown joined plot attachment %q", batch.Attachment)
	}
	texture, err := l.materializePlotBatch(fog, part, parent, batch, vec3{})
	report.Texture = texture
	return report, err
}

func plotBatchDrawShape(batch *terrain.PlotBatch) nap.RestShape {
	shape := batch.Material
	depth := shape.Raster.Depth
	if batch.Attachment == nap.PlotGround && depth != nil && depth.Flags&3 == 1 && shape.Alpha != nil && shape.Alpha.Flags&0x2001 == 1 {
		alpha := *shape.Alpha
		alpha.Flags |= 0x2000
		shape.Alpha = &alpha
	}
	return shape
}

func (l *Land) materializePlotBatch(fog mapFogSource, part *spatialPart, parent nodeRef, batch *terrain.PlotBatch, shift vec3) (SceneTexture, error) {
	light := l.window.textures.light
	if light == nil || !light.sun.Enabled {
		return SceneTexture{}, errors.New("joined plot geometry needs scene sunlight")
	}
	shape := plotBatchDrawShape(batch)
	shape.Data.UVSets = [][]nap.NIFVec2{batch.UV}
	part.points = wallPoints(batch.Vertices)
	part.colors = wallColor(batch.Normals, light.sun, shape.Material)
	part.indices = make([]int32, len(batch.Indices))
	for i, index := range batch.Indices {
		part.indices[i] = int32(index)
	}
	if shape.Material != nil {
		mat := *shape.Material
		mat.Diffuse = nap.NIFVec3{X: 1, Y: 1, Z: 1}
		shape.Material = &mat
	}
	raster, err := spatialBodyRaster(&shape, false)
	if err != nil {
		return SceneTexture{}, err
	}
	base, decaled := joinedDecalBase(&shape)
	shader, slot, err := spatialShader(&base, [3]float32{}, raster, spatialVertex)
	if err != nil {
		return SceneTexture{}, err
	}
	stream, _, _ := strings.Cut(batch.Prototype, "::")
	var decal cachedTexture
	if decaled {
		if decal, err = l.window.loadModelTexture(stream, shape.TextureFiles[joinedDecalSlot]); err != nil {
			return SceneTexture{}, err
		}
		if shader, err = joinedDecalShader(&shape, shader, decal); err != nil {
			return SceneTexture{}, err
		}
	}
	var tex cachedTexture
	if slot >= 0 {
		if slot >= len(shape.TextureFiles) {
			return SceneTexture{}, fmt.Errorf("joined material has no texture at slot %d", slot)
		}
		tex, err = l.window.loadModelTexture(stream, shape.TextureFiles[slot])
	}
	if err != nil {
		return SceneTexture{}, err
	}
	shader = mapSpatialShader(shader, l.units.fogWidth, l.units.fogHeight, false, true)
	if err := l.createSpatialPartUnder(parent, &shape, part, tex, shader, slot); err != nil {
		return SceneTexture{}, err
	}
	if decaled {
		if err := bindSpatialMaterialTexture(part, part.material, "decal_tex", "decal", decal); err != nil {
			return SceneTexture{}, err
		}
	}
	if err := l.bindModelMapFog(part, fog, [3]float32{shift.X, shift.Y, shift.Z}); err != nil {
		return SceneTexture{}, err
	}
	return tex.info, nil
}

func (l *Land) publishPlotBatchImage(n *plotNodes, role terrain.PlotEntityPart, image int, shift vec3) error {
	joined := &n.joined
	count := len(joined.source)
	if count == 0 {
		return nil
	}
	if !joined.fog.reached || image < 0 {
		return errors.New("Plot joined image lost its actual materialization")
	}
	needed := (image + 1) * count
	if needed < count {
		return errors.New("Plot joined image count overflow")
	}
	if needed > len(joined.figure.parts) {
		joined.figure.parts = append(joined.figure.parts, make([]spatialPart, needed-len(joined.figure.parts))...)
		joined.mapShifts = append(joined.mapShifts, make([]vec3, needed-len(joined.mapShifts))...)
	}
	s := scene{w: l.window}
	for i, batch := range joined.source {
		ground := batch.Attachment == nap.PlotGround
		if ground != (role == terrain.PlotGroundEntityBody) {
			continue
		}
		if joined.omitted[i] {
			continue
		}
		index := image*count + i
		part := &joined.figure.parts[index]
		joined.mapShifts[index] = shift
		if part.mesh == nil {
			if part.node != nil {
				return errors.New("Plot joined image retained an incomplete native part")
			}
			parent := n.buildings
			if batch.Attachment == nap.PlotShadow {
				parent = n.shadow
			}
			if ground {
				parent = n.ground
			}
			part.bodyClass = joined.figure.parts[i].bodyClass
			_, buildErr := l.materializePlotBatch(joined.fog, part, parent, batch, shift)

			if part.node != nil {
				s.set(part.node, "set_visible", false)
				part.visible = false
			}
			if err := errors.Join(buildErr, s.err); err != nil {
				return err
			}
		}

		s.set(part.node, "set_position", vec3{shift.X * n.plotSize, shift.Y * n.plotSize, shift.Z * n.plotSize})
		s.set(part.node, "force_update_transform")
		if s.err != nil {
			return s.err
		}
		if err := l.bindModelMapFog(part, joined.fog, [3]float32{shift.X, shift.Y, shift.Z}); err != nil {
			return err
		}
		part.visible = !batch.Material.Hidden
		s.set(part.node, "set_visible", part.visible)
		if s.err != nil {
			return s.err
		}
	}
	return nil
}

func (l *Land) hideUnusedPlotBatchImages(n *plotNodes, parents, grounds int) error {
	joined := &n.joined
	count := len(joined.source)
	if count == 0 {
		return nil
	}
	s := scene{w: l.window}
	for index := range joined.figure.parts {
		part := &joined.figure.parts[index]
		used := parents
		if joined.source[index%count].Attachment == nap.PlotGround {
			used = grounds
		}
		if index/count >= used && part.node != nil {
			s.set(part.node, "set_visible", false)
			part.visible = false
		}
	}
	return s.err
}
