// SPDX-License-Identifier: MIT
package citylayout

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/cvrandom"
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strings"
)

type modelKey struct {
	path, node     string
	named, generic bool
}
type source struct {
	parts []nap.CityPart
	found bool
	art   nap.AssetRef
}

type Repository struct {
	Catalog   *assets.Catalog
	SkinCPU   *nap.SkinCPUProjection
	models    map[string]*nap.Rig
	files     map[string]nap.AssetRef
	templates map[modelKey]source
	builders  map[string]builderModel
	pool      *lsystem.InstancePool
}
type Part struct {
	Source   *nap.CityPart
	Local    lsystem.DefinitionTransform
	Path     string
	Art      nap.AssetRef
	Building int32
}

type PendingBuilder struct {
	Building int32
	Builder  string
}
type Scene struct {
	Parts               []Part
	Pose                lsystem.CityRootPose
	BuildingPoints      map[int32][3]float32
	Generics, Buildings int
	Missing             []string
	Wall                *GateReport

	Partial      []string
	Pending      []PendingBuilder
	LastSeed     uint32
	regionMargin float32
}

func (s *Repository) rig(path string) (*nap.Rig, nap.AssetRef, error) {
	if m := s.models[path]; m != nil {
		return m, s.files[path], nil
	}
	m, art, err := nap.LoadRig(s.Catalog, path)
	if err != nil {
		return nil, nap.AssetRef{}, err
	}
	if s.models == nil {
		s.models = map[string]*nap.Rig{}
		s.files = map[string]nap.AssetRef{}
	}
	s.models[path], s.files[path] = m, art
	return m, art, nil
}

func (s *Repository) load(k modelKey) (source, error) {
	if v, ok := s.templates[k]; ok {
		return v, nil
	}
	if s.templates == nil {
		s.templates = map[modelKey]source{}
	}
	model, art, e := s.rig(k.path)
	if errors.Is(e, fs.ErrNotExist) {
		s.templates[k] = source{}
		return source{}, nil
	}
	if e != nil {
		return source{}, e
	}
	parts, ok, e := model.CityParts(k.node, k.named, k.generic, s.SkinCPU)
	if e != nil {
		return source{}, fmt.Errorf("city art %q, node %q: %w", k.path, k.node, e)
	}
	v := source{parts, ok, art}
	s.templates[k] = v
	return v, nil
}

type Random = cvrandom.Random

func (repo *Repository) Generate(src *lsystem.CitySources, surface *terrain.Surface, crt *graphicscrt.Stream, circles []lsystem.Circle, previous *Scene, publish func(lsystem.Circle) error) (*Scene, error) {
	if src == nil || surface == nil || crt == nil || repo.Catalog == nil {
		return nil, errors.New("incomplete City graphical publication")
	}
	h, _ := surface.LightingSource()
	if h == nil {
		return nil, errors.New("City layout requires actual terrain relief")
	}
	ds, def, p := src.Detail, src.Definition, lsystem.DefinitionPrecision24
	if repo.pool == nil {
		pool, e := lsystem.NewInstancePool(32)
		if e != nil {
			return nil, e
		}
		repo.pool = pool
	}

	margin := ds.RegionSwell
	if margin == math.MaxFloat32 {
		margin = 0
		if previous != nil {
			margin = previous.regionMargin
		}
	}
	region, e := seedCityRegion(circles, margin, p)
	if e != nil {
		return nil, e
	}
	origin := src.BodyOrigin
	point := [2]float32{origin[0], origin[1]}
	body := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1, Translation: origin}
	height, e := h.HeightAt([3]float32{point[0], point[1], 0}, false)
	if e != nil {
		return nil, e
	}
	water := h.WaterElevation()
	pose, e := lsystem.ComposeCityRootPose(lsystem.CityRootPoseInput{PlotPoint: point, PlotSize: src.PlotSize, LayoutSize: ds.LayoutSize, RootWidth: def.Geometry.Nodes[def.Geometry.Root].Dimensions.Width, TwistRadians: ds.Twist, TerrainHeight: height, WaterHeight: water, BodyWorld: body}, p)
	if e != nil {
		return nil, e
	}
	out := &Scene{Pose: pose, regionMargin: margin}
	var rng Random
	if previous != nil {
		rng = Random(previous.LastSeed)
	}
	run := lsystem.CityLayout{Definition: def, Context: src.Context, Pose: pose, ProductionWateriness: ds.ProductionWater, GenericCount: src.Generics, Draw: rng.Draw,
		Placement: lsystem.CityNodePlacementContext{OwnerTransform: pose.World, NodeWateriness: ds.NodeWater, WaterLevel: water, Precision: p, TerrainHeight: func(at [3]float32) (float32, error) { return h.HeightAt(at, false) }, RegionAllows: func(at [2]float32) (bool, error) { return region.Allows(at), nil }},
		SeedRoot: func() error {

			rng = Random(crt.First(graphicscrt.Coordinate(int(src.Plot[0]), int(src.Plot[1]))) % 32767)
			return nil
		}}
	if ds.Coast != nil {
		coast := *ds.Coast
		coast.CRT = crt
		coast.Plot, coast.Origin = src.Plot, point
		coast.Classify = func(at [2]float32) (lsystem.CitySpecialPlot, error) {
			t, ok := surface.TileAtWorld(at)
			if !ok {
				return lsystem.CitySpecialMissing, nil
			}
			if t.Lake {
				return lsystem.CitySpecialLake, nil
			}
			return lsystem.CitySpecialOther, nil
		}
		run.Special = &coast
	}
	var wall wallBuild
	var wonderParts []gatePart
	place := func(i *lsystem.Instance, ref lsystem.ArtRefDefinition, key modelKey, id int32, scale float32, template source) (bool, error) {
		if !template.found {
			var err error
			template, err = repo.load(key)
			if err != nil {
				return false, err
			}
		}
		if !template.found {
			out.Missing = append(out.Missing, key.path+"::"+key.node)
			return !key.generic, nil
		}
		anchor, e := lsystem.CityModelAnchor(i.Transform.Translation, pose.World, ref.Transform.Translation, p)
		if e != nil {
			return false, e
		}

		root := template.parts[len(template.parts)-1].Local
		if !key.generic {
			alignment := lsystem.CityAlignment{
				River: src.RiverBank, PlotSize: src.PlotSize,
				PushAxis: [3]float32{1, 0, 0},
				Water:    h.WaterElevation, Height: h.HeightAt,
				InvalidLists: func() { out.Partial = append(out.Partial, key.path+" inconsistent Coast aligner lists") },
			}
			at := [2]float32{i.Transform.Translation[0], i.Transform.Translation[1]}
			if err := alignment.Adjust(ref, at, pose.World, &anchor, &root, p); err != nil {
				return false, fmt.Errorf("city art %q: %w", key.path, err)
			}
		}
		for j := range template.parts {
			asset := &template.parts[j]
			model := asset.Local
			if !key.generic {
				model, e = asset.AtRoot(root, p)
				if e != nil {
					return false, e
				}
			}
			placement := lsystem.CityModelPlacementInput{OwnerRotation: pose.RelativeToBody.Rotation, ArtRefRotation: ref.Transform.Rotation, Anchor: anchor, PlotPoint: point, EffectiveScale: scale}
			local, e := lsystem.ComposeCityModelTransform(model, placement, p)
			if e != nil {
				return false, e
			}
			if !asset.Shadow {
				noContour, forceWater := false, false
				if !key.generic {
					noContour, e = lsystem.CityScalarBool(ref.Attributes, "bNoContour")
					if e != nil {
						return false, e
					}
					if !noContour {
						forceWater, e = lsystem.CityScalarBool(ref.Attributes, "bForceWaterHeight")
						if e != nil {
							return false, e
						}
					}
				}
				if !noContour {
					ground := lsystem.CityModelGroundInput{ReferenceHeight: origin[2], WorldUp: [3]float32{0, 0, 1}}
					if forceWater {
						ground.TerrainHeight = water
					} else {
						ground.CurvatureBias, e = lsystem.CityScalarNumber(ref.Attributes, "fCurvatureBias", 0)
						if e != nil {
							return false, e
						}
						sample, e := h.AtWorld([3]float32{anchor[0], anchor[1], 0})
						if e != nil {
							return false, e
						}
						ground.TerrainHeight, ground.TerrainNormal = sample.Z, sample.Normal
						if !key.generic && water > sample.Z {

							ground.TerrainHeight, ground.TerrainNormal = water, ground.WorldUp
						} else if !sample.Inside {
							ground.TerrainNormal = ground.WorldUp
						}
					}
					if key.generic {
						local, e = lsystem.ProjectCityModelGround(local, ground, p)
					} else {
						local, e = lsystem.ProjectCityGoalGround(local, ground, forceWater, p)
					}
					if e != nil {
						return false, e
					}
				}
			}
			if !key.generic && src.Wall != nil && src.Wall.HasGateWonder && src.Wall.Outline != nil && id == src.Wall.Outline.Wonder {
				wonderParts = append(wonderParts, gatePart{len(out.Parts), model, placement})
			}
			out.Parts = append(out.Parts, Part{asset, local, key.path, template.art, id})
		}
		if key.generic {
			out.Generics++
		} else {
			out.Buildings++
		}
		return true, nil
	}
	run.Generic = func(i *lsystem.Instance, ref lsystem.ArtRefDefinition, debit func()) error {
		path, n, found := strings.Cut(src.GenericDirectory+ref.Target, "::")
		scale, e := lsystem.CityModelScale(ref.Transform.Scale, 1, ds.BuildingScale, p)
		if e != nil {
			return e
		}
		placed, err := place(i, ref, modelKey{path, n, found, true}, -1, scale, source{})
		if err == nil && placed {
			debit()
		}
		return err
	}
	run.Building = func(i *lsystem.Instance, g lsystem.CityGoal, ref lsystem.ArtRefDefinition) (bool, error) {
		art, ok := src.Art[g.Building]
		if !ok {
			return false, fmt.Errorf("missing selected SDK building %d", g.Building)
		}
		path := art.NIF
		if override, ok := lsystem.CityScalarText(ref.Attributes, "szNIF"); ok {
			path = override
		}
		var generated source
		if builder, ok := lsystem.CityScalarText(ref.Attributes, "szBuilder"); ok {
			var err error
			switch strings.ToLower(builder) {
			case "greatwallbuilder":
				generated, path = generatedRoot(), ""
			case "wallbuilder":
				wall = wallBuild{}
				generated, path, err = repo.cityWall(src, pose.World, i, ref, surface, h, &wall)
			case "aqueductbuilder":
				generated, path, err = repo.aqueduct(src, h, region, crt, publish)
			default:
				return false, fmt.Errorf("City building %d has unknown builder %q", g.Building, builder)
			}
			if err != nil {
				return false, fmt.Errorf("City building %d %s: %w", g.Building, builder, err)
			}
			if !generated.found {
				return false, fmt.Errorf("City building %d %s produced no root", g.Building, builder)
			}
		}
		if art.KFM != "" {
			anim, e := lsystem.CityScalarInt(ref.Attributes, "iPlayAnimationID", -1)
			if e != nil {
				return false, e
			}
			if anim >= 0 {
				out.Partial = append(out.Partial, fmt.Sprintf("%s animation %d", art.KFM, anim))
			}
		}
		scale, e := goalModelScale(art.Scale, ds.BuildingScale, ref.Transform.Scale, generated.found, p)
		if e != nil {
			return false, e
		}
		return place(i, ref, modelKey{path: path}, g.Building, scale, generated)
	}
	g, e := run.Generate(repo.pool, src.Plan)
	if e != nil {
		if g != nil {
			g.Discard()
		}
		return nil, e
	}
	out.BuildingPoints, e = g.CityBuildingPoints(pose.World, p)
	if e = errors.Join(e, g.ReleaseRoot()); e != nil {
		return nil, e
	}
	if wall.report.Traced != 0 {
		if e := wall.placeWonder(out.Parts, wonderParts, p); e != nil {
			return nil, e
		}

		report := wall.report
		out.Wall = &report
	}
	if e := out.contourShadows(h, body, src.ContourOffset); e != nil {
		return nil, e
	}
	out.LastSeed = uint32(rng)
	return out, nil
}

func goalModelScale(sdk, detail, ref float32, generated bool, p lsystem.DefinitionPrecision) (float32, error) {
	if generated {
		detail = 1
	}
	return lsystem.CityModelScale(sdk, detail, ref, p)
}

func QueryRadius(plot float32) float32 { return plot * math.Float32frombits(0x3f87c41e) }
