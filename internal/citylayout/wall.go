// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func cityWallMasks(v *lsystem.CityWallSources, ref lsystem.ArtRefDefinition) ([]string, string) {
	post, segment := v.PostMask, v.SegmentMask
	if mask, ok := lsystem.CityScalarText(ref.Attributes, "szPostArtFile"); ok {
		post = mask
	}
	if mask, ok := lsystem.CityScalarText(ref.Attributes, "szWallArtFile"); ok {
		segment = mask
	}
	era := "eu_med"
	if strings.EqualFold(v.ActiveEra, "ERA_ANCIENT") || strings.EqualFold(v.ActiveEra, "ERA_CLASSICAL") {
		era = "eu_an"
	}
	paths := []string{"01", "02", "04"}
	for i, id := range paths {
		paths[i] = strings.ReplaceAll(strings.ReplaceAll(segment, "%1", id), "%2", era)
	}
	return paths, strings.ReplaceAll(post, "%1", era)
}

func cityWallOutline(src *lsystem.CitySources, frame lsystem.DefinitionTransform, owner *lsystem.InstanceOwner) ([][2]float32, error) {
	if src.Wall.Override {
		return src.Wall.Points, nil
	}
	instances, err := owner.EnumerateInstances()
	if err != nil {
		return nil, err
	}
	g := src.Definition.Geometry
	layout := presentation.CityWallLayout{Root: g.Nodes[g.Root].Dimensions, Frame: frame, Tweak: src.Wall.Tweak}
	if o := src.Wall.Outline; o != nil {
		layout.LargeLeafMinSize, layout.LargeLeafMargin = o.LargeLeafMinSize, o.LargeLeafMargin
	}
	for _, i := range instances {
		layout.Leaves = append(layout.Leaves, lsystem.InstanceFootprintInput{Dimensions: g.Nodes[i.Definition].Dimensions, Transform: i.Transform})
	}
	return presentation.TraceCityWall(layout)
}

func (repo *Repository) cityWall(src *lsystem.CitySources, frame lsystem.DefinitionTransform, node *lsystem.Instance, ref lsystem.ArtRefDefinition, surface *terrain.Surface, relief *terrain.Relief, build *wallBuild) (source, string, error) {
	v := src.Wall
	if v == nil {
		return source{}, "", errors.New("missing SDK wall sources")
	}
	segments, post := cityWallMasks(v, ref)
	points, err := cityWallOutline(src, frame, node.Owner)
	if err != nil {
		return source{}, "", err
	}
	points, err = repo.editOutline(build, src, node, ref, surface, relief, points)
	if err != nil {
		return source{}, "", err
	}
	offset, err := presentation.OffsetBuilderPath(points, v.Offset, false)
	if err != nil {
		return source{}, "", err
	}
	center := [2]float32{src.BodyOrigin[0], src.BodyOrigin[1]}
	path, err := presentation.ProjectCityWall(offset, center, func(p [2]float32) (float32, error) {
		return relief.HeightAt([3]float32{p[0], p[1], 0}, true)
	})
	if err != nil {
		return source{}, "", err
	}
	if len(path.Points) < 2 {
		return generatedRoot(), "", nil
	}

	a := lsystem.InstancePoint(frame, [3]float32{}, lsystem.DefinitionPrecision24)
	b := lsystem.InstancePoint(frame, [3]float32{1, 1, 0}, lsystem.DefinitionPrecision24)
	length := float32(max(math.Abs(float64(a[0]-b[0])), math.Abs(float64(a[1]-b[1]))))
	count := len(path.Points)
	if path.Closed {
		count--
	}
	plan := presentation.BuilderPlan{Points: path.Points, UnitLength: length, MainScale: 1, HeightScale: 1, PostOrientation: 2, PostTemplates: 1,
		Edges: make([]presentation.BuilderEdge, len(path.Points)-1), Posts: make([]presentation.BuilderPost, count)}
	for _, n := range []int{1, 2, 4} {
		plan.Segments = append(plan.Segments, presentation.BuilderSegment{Enabled: true, Units: n})
	}
	for j := range plan.Edges {
		plan.Edges[j] = presentation.BuilderEdge{Enabled: true, Selected: -1, Alignment: identity().Rotation}
	}
	for j := range plan.Posts {
		plan.Posts[j].Enabled = true
	}
	segments = build.selectGates(&plan, segments, v.HasGateWonder)
	return repo.buildChain(plan, segments, []string{post})
}
