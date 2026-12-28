//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
)

func spatialOverlayHead(plot float32) string {
	return fmt.Sprintf(`uniform sampler2D land_depth:filter_nearest,repeat_disable;
`+mapFogProjectionDeclaration+`varying highp float river_z;
varying highp vec2 fog_xy;
varying highp vec2 fog_uv;
varying highp vec4 source_light;
void vertex(){fog_xy=VERTEX.xz*4.;fog_uv=projected_map_fog(VERTEX);river_z=VERTEX.y*%.9e;source_light=vec4(CUSTOM0.rgb,UV2.x);}
`, plot) + spatialDisplayRGB
}

func overlayFitsMesh(vertices, indices, moreVertices, moreIndices int) bool {
	return moreVertices <= math.MaxInt32/3-vertices && moreIndices <= math.MaxInt32-indices
}

func appendOverlay(g *plotGeometry, points []nap.NIFVec3, sh *nap.RiverPart, uvSet int, size image.Point, plot float32, lit func(int) ([4]float32, error)) error {
	if uvSet < 0 || uvSet >= len(sh.Data.UVSets) || len(sh.Data.UVSets[uvSet]) != len(points) {
		return errors.New("overlay geometry lacks its source UV stream")
	}
	for _, idx := range sh.Data.TriangleIndices {
		if int(idx) >= len(points) {
			return errors.New("overlay index outside source points")
		}
	}
	first := len(g.point)
	n := len(points)
	if !overlayFitsMesh(first, len(g.indices), n, len(sh.Data.TriangleIndices)) {
		return errors.New("overlay geometry exceeds native mesh width")
	}

	xyz := slices.Grow(g.point, n)
	coords := slices.Grow(g.uv, n)
	rgb := slices.Grow(g.rgb, n)
	light := slices.Grow(g.light, n)
	for i, p := range points {
		color, e := lit(i)
		if e != nil {
			return e
		}
		uv := sh.Data.UVSets[uvSet][i]
		xyz = append(xyz, [3]float32{float32(size.X)*.5 + p.X/plot, p.Z / plot, float32(size.Y)*.5 - p.Y/plot})
		coords = append(coords, [2]float32{uv.X, uv.Y})
		rgb = append(rgb, [3]float32{color[0], color[1], color[2]})
		light = append(light, [2]float32{color[3], 0})
	}
	indices := slices.Grow(g.indices, len(sh.Data.TriangleIndices))
	for _, i := range sh.Data.TriangleIndices {
		indices = append(indices, int32(first)+int32(i))
	}
	g.point, g.uv, g.rgb, g.light, g.indices = xyz, coords, rgb, light, indices
	return nil
}

const overlayBounds = `
 ivec2 cell=ivec2(floor(fog_xy));
 if(any(lessThan(cell,ivec2(0)))||any(greaterThanEqual(cell,ivec2(%.0f,%.0f)))){discard;}
`
const overlayFog = "visibility=" + mapFogProjectedRGB + ";"
const overlayDepth = `
 const int step_z=%d;
 vec2 lattice=(fog_xy*0.25+vec2(0.5))*16.0/float(step_z);
 ivec2 origin=ivec2(floor(lattice))*step_z;
 vec2 f=fract(lattice);
 ivec2 middle=origin+(f.x>f.y?ivec2(step_z,0):ivec2(0,step_z));
 float a0=texelFetch(land_depth,origin,0).r;
 float b0=texelFetch(land_depth,middle,0).r;
 float d0=texelFetch(land_depth,origin+ivec2(step_z),0).r;
 float height=(a0*(1.0-max(f.x,f.y))+d0*min(f.x,f.y)+b0*abs(f.x-f.y))*255.0*%.9e;
 if(height>river_z){discard;}
`

func (l *Land) overlayVisibility(size image.Point, light *preparedLight) string {
	if l.mapped != nil {
		return fmt.Sprintf(overlayBounds+"vec3 visibility=vec3(1.);if((CAMERA_VISIBLE_LAYERS & %du)==0u){"+overlayFog+"}", float64(size.X*4), float64(size.Y*4), plotGroundLayer)
	}
	return fmt.Sprintf(overlayBounds+"vec3 visibility=vec3(1.);if((CAMERA_VISIBLE_LAYERS & %du)==0u){"+overlayFog+"}"+overlayDepth, float64(size.X*4), float64(size.Y*4), plotGroundLayer, light.waterDepth.Step, light.waterDepth.ZScale)
}

func (l *Land) uploadOverlay(s *scene, owner *spatialOverlay, g plotGeometry, code string, priority int, light *preparedLight) (*spatialPart, error) {
	return l.uploadOverlayProgram(s, owner, g, code, nil, priority, light)
}

func (l *Land) uploadSourceDisplayOneOneOverlay(s *scene, owner *spatialOverlay, g plotGeometry, emission sourceDisplayOneOneEmission, priority int, light *preparedLight) (*spatialPart, error) {
	return l.uploadOverlayProgram(s, owner, g, "", &emission, priority, light)
}

func (l *Land) uploadOverlayProgram(s *scene, owner *spatialOverlay, g plotGeometry, code string, emission *sourceDisplayOneOneEmission, priority int, light *preparedLight) (*spatialPart, error) {
	owner.parts = append(owner.parts, spatialPart{})
	p := &owner.parts[len(owner.parts)-1]
	p.node = s.add(l.units.port, "MeshInstance3D")
	s.set(p.node, "set_layer_mask", l.overlayLayer())
	if s.err != nil {
		return nil, s.err
	}
	if emission == nil {
		if e := l.uploadPlotMesh(p, g, cachedTexture{}, l.captureSpatialShader(code)); e != nil {
			return nil, e
		}
	} else if e := l.uploadPlotMeshSourceDisplay(p, g, *emission); e != nil {
		return nil, e
	}
	if e := l.bindCanonicalMapFog(p, l.source); e != nil {
		return nil, e
	}
	if l.mapped == nil {
		if e := bindSpatialTexture(p, "land_depth", cachedTexture{ref: light.depth}); e != nil {
			return nil, e
		}
	}
	s.set(p.material, "set_render_priority", priority)
	b := overlayMeshBounds(l.source.Fog().Size(), g.point)
	l.units.minY = min(l.units.minY, b.low)
	l.units.maxY = max(l.units.maxY, b.high)
	if l.mapped != nil {
		owner.addBounds(b)
	}
	return p, s.err
}

func (l *Land) overlayLayer() int {
	if l.mapped != nil {
		return plotGroundLayer | mappedOverlayLayer
	}
	return ordinarySceneLayer
}
