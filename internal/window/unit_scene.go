//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
#include "scene.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"unsafe"
)

type UnitFigure struct {
	PrimaryColor         nap.UnitPrimaryColor
	MoveSequences        [3]int
	Generation           uint64
	Serial               uint64
	Member               int
	NIF, KFM             string
	Sequence             int
	Point, Color         [3]float32
	Yaw, Scale, PlotSize float32
}

type ShaderDescriptorResult struct {
	Shape     uint32
	Parameter int
	Result    uint32
}

type UnitFigurePartialMaterial struct {
	LegacyFlags                                          uint16
	AmbientBits, DiffuseBits, SpecularBits, EmissiveBits [3]uint32
	GlossinessBits, AlphaBits                            uint32
}

type UnitFigurePartialSource struct {
	Reason                               string
	Incarnation                          uint32
	Frame                                uint64
	PacketRow                            int
	PacketRowKnown, OrdinaryEffect       bool
	ImportIdentity                       string                                  `json:",omitempty"`
	GeneratedRoot                        presentation.GeneratedModelRootIdentity `json:",omitzero"`
	RootView                             nap.CurrentView
	RootSource                           string
	SourceKey, RenderClass               int32
	OccurrenceView                       nap.CurrentView
	OccurrenceObject                     int
	OccurrenceSource                     string
	Shape                                uint32
	Name, Shader                         string
	Bones, Positions, Normals, Color0    int
	HasVertex, HasMaterial, HasTexturing bool
	Light, MCS, ApplyMode                uint32
	VertexFlags                          uint16
	Material                             *UnitFigurePartialMaterial `json:",omitempty"`
}

type UnitFigureReport struct {
	ShaderDescriptorResults   []ShaderDescriptorResult `json:",omitempty"`
	Degraded                  bool                     `json:",omitempty"`
	DegradedPrefix            bool                     `json:",omitempty"`
	Particles                 []ParticleDrawReport     `json:",omitempty"`
	WorldFlag                 bool                     `json:",omitempty"`
	OrdinaryEffect            bool                     `json:",omitempty"`
	Parent                    bool                     `json:",omitempty"`
	Serial                    uint64
	Member, Shapes, Triangles int
	NIF, KFM, KF              nap.AssetRef
	Textures                  []SceneTexture
	Partial                   []string                 `json:",omitempty"`
	PartialSource             *UnitFigurePartialSource `json:",omitempty"`
}
type spatialPart struct {
	fixed                      *fixedMaterialPasses
	flagUniforms               *flagMaterialUniforms
	rigidUniforms              *rigidMaterialUniforms
	unitOrder                  float32
	unitBlend                  bool
	skinSource                 *residentUnitSkinPartition
	skinStream                 *skinStreamSlot
	skinGroup                  *skinBatch
	placement                  currentPlacement
	skinSlot                   int
	poseMoving                 bool
	rigidPose                  *rigidPoseProgram
	groundVersion              *waterGroundVersion
	groundApplied              *waterGroundInputs
	sourceDraw                 currentSourceNativeInstance
	displayTarget              spatialTargetBorrow
	displayInstance            uint64
	displayPending             bool
	currentGenerated           *currentGeneratedSlot
	currentSkin                *currentOrdinarySkinSlot
	currentParticle            *currentParticleSlot
	currentParticleUV          []nap.NIFVec2
	currentParticleReport      ParticleDrawReport
	currentBaseTexture         *C.x5_texture
	mapFogBound                bool
	mapFogState                *currentMapTextureMaterial
	mapFogFrame                currentTexturePositionFrame
	mapFogMaterial, mapFogTail nodeRef
	currentColorCode           string
	currentProgram             *currentUnitProgram
	currentSampler             CurrentOrdinarySampler
	unitMech                   *unitMechMaterial
	resident                   *residentSpatial
	auxUVSet                   *uint32
	currentLight               *currentRigidLight
	currentEnvironment         *currentEnvironmentPass
	currentEnvironmentIssue    string
	currentDecals              *currentDecalChain
	auxLighting                bool
	retainedProgramMesh        bool
	renderLayer                int
	bodyClass                  int
	bodyPriority               int32
	sceneStage                 nap.CurrentSkinStageFamily
	deferAlpha                 bool

	indices []int32

	material                                    nodeRef
	colors                                      [][4]byte
	mapping                                     *spatialUV
	glowMapping                                 *spatialUV
	normalSource, tangentSource, binormalSource [][3]float32
	auxUV                                       [][2]float32
	node                                        nodeRef
	mesh                                        *C.x5_unit_mesh
	points                                      [][3]float32
	alpha                                       float32
	visible                                     bool

	currentAuxiliaryMipBindings [3]int
}
type spatialFigure struct {
	current      *currentUnitFigure
	resource     loadedGround
	rest, active *nap.Clip
	running      bool
	issued       UnitFigure
	cameraEye    nap.NIFVec3
	cameraBasis  nap.NIFMatrix3Raw
	src          UnitFigure
	mesh         *nap.Pose
	clip         *nap.Playback
	layers       *nap.LayerPlayback
	parts        []spatialPart
	elapsed      float64
	report       UnitFigureReport
	kept         bool
}
type figureKey struct {
	flag            bool
	effect          nap.CurrentImportIdentity
	generatedEffect presentation.GeneratedModelRootIdentity
	serial          uint64
	member          int
	parent          bool
}

func (key figureKey) ordinaryEffect() bool {
	return !key.effect.IsNull() || !key.generatedEffect.IsZero()
}

type unitScene struct {
	buffers          unitDrawBuffers
	roster           *unitRoster
	skinGroups       skinBatchScene
	motion           unitMotionScene
	pan              unitPanScene
	currentRawDraw   nap.CurrentShaderDrawScratch
	overlays         cameraOverlayDraws
	yields           yieldScene
	figureRoot       nodeRef
	selection        *groundActor
	culture          cultureDraws
	indicators       map[indicatorKey]*plotIndicatorActor
	indicatorOrder   []*plotIndicatorActor
	indicatorSource  *presentation.PlotIndicators
	strategy         canvasActor
	route            routeOverlay
	indicatorView    indicatorCameraView
	indicatorVisible []*plotIndicatorActor
	indicatorHit     struct {
		x, y  int
		valid bool
		help  string
	}
	plotTime                float64
	indicatorMoving         bool
	walls                   map[uint64]*wallNodes
	wallGroups              []terrain.WallGroup
	wallMask                presentation.RenderMask
	bridgeCount             int
	structures              map[uint64]*nativeCityStructure
	fxCities                map[uint64]*cityFXActor
	fxOrder                 []uint64
	cityField               *presentation.AmbientField
	fxMask                  presentation.RenderMask
	inlineTime              nap.InlineTimeCache
	features                map[uint64]*featureActor
	cityOrder               uint64
	cities                  map[uint64]*cityActor
	flags                   map[uint64]*worldFlagFigure
	plotOwners              map[placedModelOwner]*plotNodes
	plotOrder               []placedModelOwner
	plotModels              map[plotModelKey]*nap.PlotModel
	plotLights              map[string]nap.StaticLightRig
	elapsed                 float64
	fogSource               *presentation.Visibility
	fogState                *currentMapFogState
	fogWidth, fogHeight     int
	marks                   spatialFigure
	routes, rivers          spatialOverlay
	planes                  terrainPlaneDraws
	container, port, camera nodeRef
	captions                *mapCaptionView
	sourceDisplayDomain     bool
	sourceDisplayProfile    sourceDisplayTargetProfile
	tiles                   map[terrain.TileInstance]*tileFigure
	animatedTiles           []animatedTile
	animatedTilesKnown      bool
	fog                     *C.x5_texture
	figures                 map[figureKey]*spatialFigure
	width, height           int
	minY, maxY              float32
	bearing                 float32
}

func (l *Land) unitViewport(width, height int) error {
	if l.units != nil {
		return nil
	}
	profile, err := l.selectedSourceDisplayProfile()
	if err != nil {
		return err
	}
	s := scene{w: l.window}
	container := s.add(l.root, "SubViewportContainer")
	s.compositeViewport(container)
	s.set(container, "set_as_top_level", true)
	s.set(container, "set_mouse_filter", 2)
	s.set(container, "set_stretch", true)
	s.set(container, "set_size", vec2{float32(width), float32(height)})
	vp := s.add(container, "SubViewport")
	s.set(vp, "set_use_own_world_3d", true)
	s.set(vp, "set_transparent_background", true)
	s.set(vp, "set_update_mode", 4)
	figureRoot := s.add(vp, "Node3D")
	cam := s.add(vp, "Camera3D")
	s.set(cam, "set_cull_mask", mappedRenderLayers)
	s.set(cam, "set_rotation", vec3{-math.Pi / 2, 0, 0})
	s.set(cam, "make_current")
	if s.err != nil {
		return s.err
	}
	profile, err = l.window.configureSourceDisplayTarget(vp, profile)
	if err != nil {
		return err
	}
	l.units = &unitScene{figureRoot: figureRoot, figures: make(map[figureKey]*spatialFigure), container: container, port: vp, camera: cam, width: width, height: height, sourceDisplayDomain: profile != sourceDisplayLegacy, sourceDisplayProfile: profile}

	if l.window.liveLands == nil {
		l.window.liveLands = make(map[*Land]struct{})
	}
	l.window.liveLands[l] = struct{}{}
	return l.buildTerrainPlanes()
}

func (l *Land) unitCameraAxes() (right, up [3]float32) {
	_, up, right = l.MapProjection().CameraAxes()
	return right, up
}
func (l *Land) unitCameraEye() vec3 {
	if p := l.capture; p != nil {
		return vec3{p.left + p.width*.5, 5000 / p.plot, p.top + p.height*.5}
	}
	if l.mapped != nil && l.mapped.frame != nil {
		h, _ := l.source.LightingSource()
		p := l.mapped.frame.Eye
		k := 1 / float64(h.PlotSize())
		return vec3{float32(float64(l.report.Width)*.5 + p[0]*k), float32(p[2] * k), float32(float64(l.report.Height)*.5 - p[1]*k)}
	}
	u := l.units
	x, y := l.mapFromScreen(float32(u.width)/2, float32(u.height)/2)
	return vec3{x, l.MapProjection().EyeHeight, y}
}
func (l *Land) updateUnitCamera() error {
	u := l.units
	if u == nil {
		return nil
	}
	s := scene{w: l.window}
	if l.mapped != nil && l.mapped.frame != nil && (l.mapped.frame.PhysicalMain || l.unitFrameIncarnation != 0) {

		if err := l.applyUnitCameraFrame(*l.mapped.frame); err != nil {
			return err
		}
	} else if l.mapped != nil && l.ordinaryZoom != nil {

		if l.unitFrameIncarnation == 0 || l.mapped.frame == nil {
			frame, _, err := l.NextUnitFrameCamera()
			if err != nil {
				return err
			}
			if err := l.applyUnitCameraFrame(frame); err != nil {
				return err
			}
		} else if u.rivers.dirty || u.routes.dirty {
			if err := l.applyUnitCameraFrame(*l.mapped.frame); err != nil {
				return err
			}
		}
	} else {
		eye := l.unitCameraEye()
		s.set(u.camera, "set_position", eye)
		if u.bearing != l.bearing {
			s.set(u.camera, "set_rotation", vec3{-math.Pi / 2, l.bearing, 0})
			u.bearing = l.bearing
		}
		if p := l.capture; p != nil {
			s.set(u.camera, "set_keep_aspect_mode", p.lens.keep)
			s.set(u.camera, "set_orthogonal", float64(p.lens.extent), float64(500/p.plot), float64(7500/p.plot))
			return s.err
		}

		far := max(2, eye.Y-u.minY+1)
		s.set(u.camera, "set_orthogonal", float64(float32(u.height)/l.scale), 0.01, float64(far))
	}
	if s.err != nil {
		return s.err
	}
	return l.projectDisplayedOverlays()
}

func (l *Land) projectDisplayedOverlays() error {
	u := l.units
	if e := l.projectRoute(); e != nil {
		return e
	}
	if e := l.projectIndicators(false); e != nil {
		return e
	}
	for _, a := range u.cities {
		if e := l.placeCity(a); e != nil {
			return e
		}
	}
	return nil
}
func shaderFloat(v float32) string { return fmt.Sprintf("%.9f", v) }

var errSpatialBlend = errors.New("unbound spatial blend")

const spatialDisplayRGB = `uniform bool x5_source_display_domain = false;
vec3 display_rgb(vec3 rgb) {
	vec3 y = clamp(rgb, vec3(0.), vec3(1.));
	if (x5_source_display_domain) { return y; }
	vec3 linear = pow((y + vec3(0.055)) / 1.055, vec3(2.4));
	if (!OUTPUT_IS_SRGB) {
		return mix(y / 12.92, linear, step(vec3(0.04045), y));
	}
	vec3 x = max(y, vec3(0.04));
	for (int i = 0; i < 2; ++i) {
		vec3 residual = x*(x*(x*0.305306011 + 0.682171111) + 0.012522878) - linear;
		x -= residual / (x*(x*0.915918033 + 1.364342222) + 0.012522878);
	}
	return x;
}
`

func blendProgram(mode string) string {
	if spatialConvertsOutput(mode) {
		return spatialDisplayRGB
	}
	return ""
}

func spatialConvertsOutput(mode string) bool {
	return mode == "blend_premul_alpha" || strings.HasPrefix(mode, "blend_factors_")
}

func spatialBlend(a *nap.NIFAlphaPropertyRaw) (mode, output string, err error) {
	if a == nil || a.Flags&1 == 0 {
		return "blend_mix", "", nil
	}
	source, destination := a.Flags>>1&15, a.Flags>>5&15
	switch {
	case source == 6 && destination == 7:
		return "blend_mix", "ALPHA=alpha;", nil
	case source == 0 && destination == 0:
		return "blend_premul_alpha", "ALBEDO=display_rgb(ALBEDO);ALPHA=0.;", nil
	case source > 7 || destination > 7:
		return "", "", fmt.Errorf("%w: %04x", errSpatialBlend, a.Flags)
	}

	weight, coverage := spatialSourceWeights[source], spatialSourceCoverage[destination]
	if weight != "" && coverage != "" {
		return "blend_premul_alpha", "ALBEDO=display_rgb(" + weight + ");ALPHA=" + coverage + ";", nil
	}
	return fmt.Sprintf("blend_factors_%d_%d", source, destination), "ALBEDO=display_rgb(ALBEDO);ALPHA=alpha;", nil
}

var (
	spatialSourceWeights  = [8]string{0: "ALBEDO", 1: "vec3(0.)", 2: "ALBEDO*ALBEDO", 3: "ALBEDO*(vec3(1.)-ALBEDO)", 6: "ALBEDO*alpha", 7: "ALBEDO*(1.-alpha)"}
	spatialSourceCoverage = [8]string{0: "0.", 1: "1.", 6: "1.-alpha", 7: "alpha"}
)

func spatialWeighted(a *nap.NIFAlphaPropertyRaw) bool {
	if a == nil || a.Flags&1 == 0 {
		return false
	}
	source, destination := a.Flags>>1&15, a.Flags>>5&15
	return source < 8 && destination < 8 && (source != 6 || destination != 7) && source|destination != 0
}

func spatialAlphaCut(a *nap.NIFAlphaPropertyRaw) string {
	if a.Flags&0x200 == 0 {
		return ""
	}
	mode := a.Flags >> 10 & 7
	switch mode {
	case 0:
		return ""
	case 7:
		return "discard;"
	}
	op := [...]string{"", "<", "==", "<=", ">", "!=", ">="}
	return "if(!(alpha " + op[mode] + " " + shaderFloat(float32(a.Threshold)/255) + "))discard;"
}

type spatialColorSource uint8

const (
	spatialMaterial spatialColorSource = iota
	spatialVertex
	spatialCurrentLighting
	spatialCurrentSun
	spatialCurrentPrimary
	spatialTextureOnly
	spatialCurrentUnlitVertex
)

func unitShader(shape *nap.RestShape, color [3]float32) (string, int, error) {

	raster, err := spatialBodyRaster(shape, false)
	if err != nil {
		return "", 0, err
	}
	return spatialShader(shape, color, raster, spatialMaterial)
}
func spatialShader(shape *nap.RestShape, color [3]float32, raster string, colors spatialColorSource) (string, int, error) {
	return spatialSurfaceShader(shape, color, raster, colors, false)
}

func spatialSurfaceShader(shape *nap.RestShape, color [3]float32, raster string, colors spatialColorSource, glow bool) (string, int, error) {
	nullBase := shape.Texturing == nil && colors == spatialCurrentPrimary
	if !nullBase && (shape.Texturing == nil || len(shape.TextureFiles) == 0 || shape.TextureFiles[0] == "") {
		return "", 0, missingMaterialBase("no source base texture")
	}
	visible := 0
	base := ""
	if !nullBase {
		base = strings.ReplaceAll(shape.TextureFiles[0], "\\", "/")
	} else {
		visible = -1
	}
	team := !nullBase && strings.EqualFold(path.Base(base), "teamcolor.bmp")
	if team {
		if len(shape.TextureFiles) <= 6 || shape.TextureFiles[6] == "" {
			return "", 0, errors.New("team-color binding has no source decal")
		}
		visible = 6
	}
	if shape.Shader != "" {
		return "", 0, fmt.Errorf("unbound NIF technique %s", shape.Shader)
	}
	for i, name := range shape.TextureFiles {
		if name != "" && i != visible && i != 0 && i != 3 && !(glow && i == 4) {
			return "", 0, missingMaterialStage(i)
		}
	}
	return spatialSurfaceShaderReader(shape, color, raster, colors, glow, visible, team)
}

func spatialSurfaceShaderReader(shape *nap.RestShape, color [3]float32, raster string, colors spatialColorSource, glow bool, visible int, team bool) (string, int, error) {
	return spatialSurfaceShaderReaderInputs(shape, color, raster, colors, glow, visible, team, len(shape.Data.UVSets))
}

func spatialSurfaceShaderReaderInputs(shape *nap.RestShape, color [3]float32, raster string, colors spatialColorSource, glow bool, visible int, team bool, reachedUVSets int) (string, int, error) {
	return spatialSurfaceShaderReaderUVInputs(shape, color, raster, colors, glow, visible, team, reachedUVSets, colors == spatialCurrentUnlitVertex)
}

func spatialSurfaceShaderReaderUVInputs(shape *nap.RestShape, color [3]float32, raster string, colors spatialColorSource, glow bool, visible int, team bool, reachedUVSets int, retainedUV bool) (string, int, error) {
	return spatialSurfaceShaderReaderSamplerInputs(shape, color, raster, colors, glow, visible, team, reachedUVSets, retainedUV, nil)
}

func spatialSurfaceShaderReaderSamplerInputs(shape *nap.RestShape, color [3]float32, raster string, colors spatialColorSource, glow bool, visible int, team bool, reachedUVSets int, retainedUV bool, sampler *CurrentOrdinarySampler) (string, int, error) {
	if sampler != nil && (visible < 0 || !retainedUV && colors != spatialCurrentPrimary) {
		return "", 0, &nap.UnsupportedCurrent{Operation: "ordinary sampler requires its selected physical reader"}
	}
	nullBase := visible < 0
	textureDecl, transform, sample := "", "", "vec4(1.0)"
	if !nullBase {
		t := shape.Texturing.Textures[visible]
		if !retainedUV && (colors == spatialCurrentPrimary || colors == spatialTextureOnly) {
			t = currentUVDescriptor(t)
		}
		if reachedUVSets <= 0 || int(t.UVSet) >= reachedUVSets {
			return "", 0, errors.New("unsupported texture mapping")
		}
		var filter, wrap, uv, code string
		var e error
		if sampler != nil {
			if e = sampler.matchesMap(t.Filter, t.Clamp); e != nil {
				return "", 0, e
			}
			v := sampler.words
			filter, e = spatialFilterWords(v.Min, v.Mag, v.Mip)
			if e == nil && retainedUV {
				uv, code, e = currentOrdinaryTextureUV(t, *sampler)
			} else if e == nil {

				uv, code, e = spatialReaderUVLayoutWords(v.AddressU, v.AddressV, true, "albedo_tex", "source", "UV")
				if e == nil {
					_, _, e = uvRows(t.Transform)
				}
			}
			wrap = currentOrdinarySamplerWrap(v)
		} else {
			filter, e = spatialFilter(t.Filter)
			if e == nil {
				if retainedUV {
					uv, code, e = currentSpatialTextureUV(t)
				} else {
					uv, code, e = spatialTextureUV(t)
				}
			}
			wrap = spatialSamplerWrap(t.Clamp)
		}
		if e != nil {
			return "", 0, e
		}
		transform = code
		textureDecl = fmt.Sprintf("uniform sampler2D albedo_tex:source_color,%s,%s;", filter, wrap)
		sample = "texture(albedo_tex," + uv + ")"
	}
	rgb := "v.rgb"
	alpha := "v.a"
	if team {
		rgb = fmt.Sprintf("mix(vec3(%s,%s,%s),v.rgb,v.a)", shaderFloat(color[0]), shaderFloat(color[1]), shaderFloat(color[2]))
		alpha = "1.0"
	}
	cut := ""
	if shape.Alpha != nil {
		cut = spatialAlphaCut(shape.Alpha)
	}
	mode, blend, e := spatialBlend(shape.Alpha)
	if e != nil {
		return "", 0, e
	}
	var factor, lightUniforms string
	switch colors {
	case spatialCurrentLighting:
		lightUniforms = "uniform vec3 current_emissive; uniform bool vertex_emissive; uniform bool vertex_diffuse;"
		factor = "(vertex_emissive ? source_color0.rgb : current_emissive)"
		alpha += "*(vertex_diffuse ? source_color0.a : opacity)"
	case spatialCurrentSun:
		lightUniforms = "uniform vec3 current_emissive; uniform vec3 current_sun;"
		factor = "clamp(current_emissive + source_color0.rgb * current_sun,vec3(0.0),vec3(1.0))"
		alpha += "*source_color0.a"
	case spatialCurrentPrimary:
		factor = "current_primary0.rgb"
		alpha += "*current_primary0.a"
	case spatialTextureOnly:
		factor = "vec3(1.0)"
	case spatialVertex:
		rgb = "source_color0.rgb*" + rgb
		alpha += "*source_color0.a"
	case spatialCurrentUnlitVertex:

		factor = "vec3(1.0)"
		rgb = "source_color0.rgb*" + rgb
		alpha += "*source_color0.a"
	case spatialMaterial:
		alpha += "*opacity"
	}
	if factor == "" {
		diffuse := nap.NIFVec3{X: 1, Y: 1, Z: 1}
		if shape.Material != nil {
			diffuse = shape.Material.Diffuse
		}
		factor = fmt.Sprintf("vec3(%s,%s,%s)", shaderFloat(diffuse.X), shaderFloat(diffuse.Y), shaderFloat(diffuse.Z))
	}
	var glowUniform, glowStage string
	if glow {
		glowUniform, glowStage, e = spatialGlowReader(shape, retainedUV && colors == spatialCurrentPrimary)
		if e != nil {
			return "", 0, e
		}
	}
	shader := fmt.Sprintf("shader_type spatial; render_mode unshaded,%s,%s; %s uniform float opacity=1.; %s%s%s void fragment(){vec4 v=%s;float alpha=%s;%s ALBEDO=%s*%s; %s%s}", raster, mode, textureDecl, blendProgram(mode)+transform, lightUniforms, glowUniform, sample, alpha, cut, rgb, factor, glowStage, blend)
	return shader, visible, nil
}

func (l *Land) BeginFigures(previous *Land) error {

	var units *unitScene
	if previous != nil && previous.mapped != nil && previous.capture == nil {
		units = previous.units
	}
	if err := l.retainFigures(previous); err != nil {
		return err
	}
	if l != previous && l.source != nil {

		mounted := units != nil && l.units == units && l.mapped != nil && l.capture == nil &&
			l.waterClock != nil && l.waterClock == previous.waterClock
		if mounted && previous.report.Rivers != nil && previous.source.SameRivers(l.source) {
			if err := l.retainRivers(previous); err != nil {
				return err
			}
		} else if err := l.drawRivers(); err != nil {
			return err
		}
		if mounted && previous.report.Routes != nil && previous.source.SameRoutes(l.source) {
			if err := l.retainRoutes(previous); err != nil {
				return err
			}
		} else if err := l.drawRoutes(previous); err != nil {
			return err
		}
		if l.capture == nil {
			if err := l.drawMarks(l.source); err != nil {
				return err
			}
		}
	}

	return nil
}

func (l *Land) retainFigures(previous *Land) error {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if previous == nil || previous.units == nil {
		return nil
	}
	if previous.window != l.window {
		return errors.New("figure viewport belongs to another window")
	}
	a := previous.report
	if !l.canRetainFigures(previous) {
		return l.refusePlotExecutionRecreation(previous)
	}
	if previous != l {
		requested, err := l.selectedSourceDisplayProfile()
		if err != nil {
			return l.failPlotContinuation(err)
		}
		inherited, err := previous.selectedSourceDisplayProfile()
		if err != nil {
			return l.failPlotContinuation(err)
		}
		if (requested.requiresUNORM8() || inherited.requiresUNORM8()) &&
			requested != sourceDisplayLegacy && requested != inherited {
			return l.failPlotContinuation(errors.New("retained viewport cannot change its selected source display profile"))
		}
		s := scene{w: l.window}
		s.set(previous.units.container, "reparent", l.root, false)
		if s.err != nil {
			return l.failPlotContinuation(s.err)
		}
		l.units, previous.units = previous.units, nil
		l.sourceDisplayMIX = previous.sourceDisplayMIX
		l.sourceDisplaySrcAlphaADD = previous.sourceDisplaySrcAlphaADD
		l.sourceDisplayTypedADD = previous.sourceDisplayTypedADD
		defer previous.releaseGroundNodes()
		if e := l.retainGround(previous); e != nil {
			return l.failPlotContinuation(e)
		}
		if e := l.retainTerrainPlanes(previous); e != nil {
			return l.failPlotContinuation(e)
		}

		if previous.unitFrameIncarnation != 0 && previous.mapped != nil && previous.mapped.frame != nil {
			if e := l.applyUnitCameraFrame(*previous.mapped.frame); e != nil {
				return l.failPlotContinuation(e)
			}
		}
		l.report.UnitRunStarts, l.report.UnitRunReturns = a.UnitRunStarts, a.UnitRunReturns
		l.report.LastUnitRunKF, l.report.LastUnitRunIssue = a.LastUnitRunKF, a.LastUnitRunIssue
		l.report.UnitPoseSamples = a.UnitPoseSamples
		l.report.FlagPoseSamples = a.FlagPoseSamples
		l.report.PlotPoseSamples = a.PlotPoseSamples
	}
	for _, f := range l.units.figures {
		f.kept = false
	}
	return nil
}
func (l *Land) EndFigures() error {
	if l.units == nil {
		return nil
	}

	for key, f := range l.units.figures {

		if !f.kept && f.current == nil {
			f.release(l.window, true)
			delete(l.units.figures, key)
		}
	}
	s := scene{w: l.window}
	s.set(l.units.figureRoot, "set_visible", l.source == nil || !l.source.MapDisplay().HideUnitFigures)
	if s.err != nil {
		return s.err
	}
	return l.updateUnitCamera()
}
func (l *Land) placeFigure(f *spatialFigure) error {
	v := f.src
	k := 1 / v.PlotSize
	offset := vec3{float32(l.report.Width)/2 + v.Point[0]*k, v.Point[2] * k, float32(l.report.Height)/2 - v.Point[1]*k}
	scale := v.Scale * k
	s := scene{w: l.window}
	for i := range f.parts {
		part := &f.parts[i]
		if part.node == nil {
			continue
		}
		part.placement = currentPlacement{}
		s.set(part.node, "set_position", offset)
		s.set(part.node, "set_rotation", vec3{0, v.Yaw, 0})
		s.set(part.node, "set_scale", vec3{scale, scale, scale})
		for _, p := range part.points {
			y := offset.Y + p[1]*scale
			l.units.minY = min(l.units.minY, y)
			l.units.maxY = max(l.units.maxY, y)
		}
	}
	return s.err
}
func convertPositions(src UnitFigure, shape *nap.RestShape, points [][3]float32, l *Land) bool {
	var changed bool
	k := 1 / src.PlotSize
	for i, v := range shape.Positions {
		value := [3]float32{v.X, v.Z, -v.Y}
		if points[i] != value {
			changed = true
			points[i] = value
		}
		y := (src.Point[2] + src.Scale*v.Z) * k
		l.units.minY = min(l.units.minY, y)
		l.units.maxY = max(l.units.maxY, y)
	}
	return changed
}

func (l *Land) bindFigureCamera(f *spatialFigure) error {
	if !f.mesh.RequiresCamera() {
		return nil
	}
	src := f.src
	if src.Scale <= 0 || src.PlotSize <= 0 {
		return errors.New("unit camera requires a positive actor and plot scale")
	}
	placement := nap.ActorTransform{Point: src.Point, Scale: src.Scale, Yaw: src.Yaw}
	view := l.MapProjection()
	worldEye := view.CameraEye(src.PlotSize)
	if l.capture != nil {
		eye := l.unitCameraEye()
		worldEye = [3]float32{(eye.X - float32(l.report.Width)*.5) * src.PlotSize, (float32(l.report.Height)*.5 - eye.Z) * src.PlotSize, eye.Y * src.PlotSize}
	}
	forward, up, right := view.CameraAxes()
	f.cameraEye, f.cameraBasis = placement.Camera(worldEye, forward, up, right)
	f.mesh.Viewpoint = &f.cameraEye
	f.mesh.CameraBasis = &f.cameraBasis
	return nil
}
func (l *Land) DrawFigure(src UnitFigure, width, height int) (out UnitFigureReport, err error) {
	out.Serial, out.Member = src.Serial, src.Member
	if e := l.unitViewport(width, height); e != nil {
		return out, e
	}
	if src.PlotSize <= 0 {
		return out, errors.New("invalid figure plot size")
	}
	key := figureKey{serial: src.Serial, member: src.Member}
	if f := l.units.figures[key]; f != nil {
		if f.current != nil {
			return out, errors.New("CURRENT Unit cannot re-enter legacy Playback DrawFigure")
		}
		if f.kept {
			return out, errors.New("duplicate member in the same figure publication")
		}
		old := f.issued
		if old.Generation == src.Generation && old.KFM == src.KFM && old.NIF == src.NIF && old.Sequence == src.Sequence && old.Color == src.Color && old.PrimaryColor == src.PrimaryColor {
			f.kept = true
			if old != src {
				f.issued = src
				f.src = src
				if err := l.placeFigure(f); err != nil {
					return out, err
				}
			}
			return f.report, nil
		}
		f.release(l.window, true)
		delete(l.units.figures, key)
	}
	resource, e := l.window.groundSource(src.KFM, src.NIF)
	if e != nil {
		return out, e
	}
	out.NIF, out.KFM = resource.nif, resource.kfm
	figure := &spatialFigure{src: src, issued: src, resource: resource}
	if src.Sequence >= 0 && src.Sequence <= 65535 {
		anim := l.window.groundClip(src.KFM, resource, uint16(src.Sequence))
		if anim.issue != "" {
			out.Partial = append(out.Partial, anim.issue)
		} else {
			figure.rest, figure.active = anim.clip, anim.clip
			figure.clip = anim.clip.Instance()
			out.KF = *anim.kf
		}
	} else {
		out.Partial = append(out.Partial, "initial animation path needs its original VM operator")
	}
	if figure.clip != nil {
		figure.mesh = figure.clip.Mesh
	} else {
		figure.mesh = resource.rig.Instance()
	}
	if e = l.bindFigureCamera(figure); e != nil {
		return out, e
	}
	if figure.clip != nil {
		e = figure.clip.At(0)
	} else {
		e = figure.mesh.Apply(nil)
	}
	if e != nil {
		return out, fmt.Errorf("%s: %w", resource.path, e)
	}
	figure.parts = make([]spatialPart, len(figure.mesh.Shapes))
	l.units.figures[key] = figure
	figure.kept = true
	for i := range figure.mesh.Shapes {
		sh := &figure.mesh.Shapes[i]
		part := &figure.parts[i]
		if len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
			continue
		}
		drawShape, tex, code, slot, extraTextures, e := l.prepareUnitFigureMaterial(resource.path, sh, part, src)
		if e != nil {
			out.Partial = append(out.Partial, sh.Name+": "+e.Error())
			continue
		}
		part.points = make([][3]float32, len(sh.Positions))
		convertPositions(src, sh, part.points, l)
		part.renderLayer = plotUnitLayer
		part.bodyClass = 22
		if e := l.createSpatialPartUnder(l.units.figureRoot, &drawShape, part, tex, code, slot); e != nil {
			return out, e
		}
		if e := l.bindUnitMechMaterial(sh, part, src.PrimaryColor); e != nil {
			return out, e
		}
		out.Shapes++
		out.Triangles += len(sh.Data.TriangleIndices) / 3
		out.Textures = append(out.Textures, tex.info)
		out.Textures = append(out.Textures, extraTextures...)
	}
	figure.report = out
	if e := l.placeFigure(figure); e != nil {
		return out, e
	}
	return out, l.updateUnitCamera()
}

func mapWeightedSurface(sh *nap.RestShape, slot int) bool {
	if !spatialWeightedOutput(sh) || !currentSingleBaseReader(sh) || hasSpatialGlow(sh) {
		return false
	}
	return slot == 0 || slot == -1 && !hasSpatialMap(sh, 0) && len(sh.TextureFiles) == 0
}

func (l *Land) createSpatialPart(sh *nap.RestShape, part *spatialPart, tex cachedTexture, code string, slot int) error {
	if l.units.sourceDisplayProfile == sourceDisplayMIXTypedADD && mapWeightedSurface(sh, slot) {
		target, err := l.currentContourBaseTarget()
		if err != nil {
			return err
		}
		code = strings.Replace(code, "uniform sampler2D albedo_tex:source_color,", "uniform sampler2D albedo_tex:", 1)
		return l.window.createSpatialPartUnderTarget(l.units.port, target, sh, part, tex, code, slot)
	}
	return l.createSpatialPartUnder(l.units.port, sh, part, tex, code, slot)
}
func (l *Land) createSpatialPartUnder(root nodeRef, sh *nap.RestShape, part *spatialPart, tex cachedTexture, code string, slot int) error {
	return l.window.createSpatialPartUnder(root, sh, part, tex, code, slot)
}
func (w *Window) createSpatialPartUnder(root nodeRef, sh *nap.RestShape, part *spatialPart, tex cachedTexture, code string, slot int) error {
	return w.createSpatialPartUnderTarget(root, spatialTargetBorrow{}, sh, part, tex, code, slot)
}

func (w *Window) createSpatialPartUnderTarget(root nodeRef, target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, tex cachedTexture, code string, slot int) error {
	return w.createSpatialPartUnderTargetProgram(root, target, sh, part, tex, code, slot, nil)
}

func (w *Window) createSourceDisplayOrdinaryOneOnePartUnder(root nodeRef, sh *nap.RestShape, part *spatialPart, tex cachedTexture, slot int, emission sourceDisplayOrdinaryOneOneEmission) error {
	return w.createSpatialPartUnderTargetProgram(root, emission.target, sh, part, tex, emission.code, slot, &emission)
}

func (w *Window) createSpatialPartUnderTargetProgram(root nodeRef, target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, tex cachedTexture, code string, slot int, oneOne *sourceDisplayOrdinaryOneOneEmission) error {
	if oneOne != nil {
		if err := oneOne.admit(w, target, sh, part, code, slot); err != nil {
			return err
		}
		if (slot >= 0) != (tex.ref != nil) {
			return errors.New("ordinary ONE/ONE material changed its BASE texture binding")
		}
	}
	if err := w.prepareResidentSpatial(sh, part, slot); err != nil {
		return err
	}
	s := scene{w: w}
	part.node = s.add(root, "MeshInstance3D")
	if part.renderLayer != 0 {
		s.set(part.node, "set_layer_mask", w.unitLayer(part.renderLayer))
	}
	if s.err != nil {
		return s.err
	}
	var priority int
	if part.currentProgram != nil {
		if err := part.currentProgram.check(); err != nil {
			return err
		}
		if code != part.currentProgram.code || part.resident != nil {
			return errors.New("CURRENT Unit binding changed its finalized Shader or vertex receiver")
		}
		priority = worldBodyPriorityMode(sh, part.bodyClass, part.deferAlpha)
	} else if part.bodyClass != 0 {
		code, priority = worldMaterialOrderMode(code, sh, part.bodyClass, part.deferAlpha)
		if part.currentParticle != nil && orderedUnitParticle(part.renderLayer, sh) {
			priority = immediateWorldPriority(part.bodyClass)
		}
	}
	var uv []nap.NIFVec2
	if part.currentProgram != nil && part.currentProgram.mechFixed != nil && part.currentSkin == nil && part.resident == nil {
		var err error
		if uv, err = part.softwareUV(sh, slot); err != nil {
			return err
		}
	} else if slot >= 0 {
		if sh.Texturing == nil || slot >= len(sh.Texturing.Textures) || int(sh.Texturing.Textures[slot].UVSet) >= len(sh.Data.UVSets) || (tex.ref == nil && (part.currentProgram == nil || part.currentProgram.mechFixed == nil || slot != 2)) {
			return errors.New("spatial part lacks its authored texture or UV set")
		}
		uv = sh.Data.UVSets[sh.Texturing.Textures[slot].UVSet]
		if len(uv) != len(part.points) {
			return errors.New("unit UV/vertex count mismatch")
		}
		if part.currentProgram == nil {
			var err error
			code, err = part.spatialBaseMipShader(code, tex, &sh.Texturing.Textures[slot])
			if err != nil {
				return err
			}
		}
	}
	if part.colors != nil && len(part.colors) != len(part.points) {
		return errors.New("spatial color/vertex count mismatch")
	}
	for _, stream := range [][][3]float32{part.normalSource, part.tangentSource, part.binormalSource} {
		if stream != nil && len(stream) != len(part.points) {
			return errors.New("spatial custom attribute/vertex count mismatch")
		}
	}
	indices := part.indices
	if indices == nil {
		if sh.CurrentGeometryData() != nil && sh.Data.SourceStrips != nil && part.resident == nil && part.currentGenerated == nil && part.currentSkin == nil && part.currentParticle == nil {

			var err error
			indices, err = currentStaticUploadIndices(sh.Data)
			if err != nil {
				return err
			}
		} else {
			indices = make([]int32, len(sh.Data.TriangleIndices))
			for k, n := range sh.Data.TriangleIndices {
				indices[k] = int32(n)
			}
		}
	}
	code = part.retainedShader(code)
	if oneOne != nil {
		if err := oneOne.codePostcondition(code, part.retainedShader("void vertex(){")); err != nil {
			return err
		}
	}
	kind := C.int(C.X5_SPATIAL_PROGRAM_NONE)
	if oneOne != nil {
		kind = C.X5_SPATIAL_PROGRAM_ONE_ONE_GREATER
	} else if target.domain && target.profile == sourceDisplayMIXTypedADD && part.weightedOutput(sh, slot) {

		if err := checkSpatialWeightedCode(code, sh.Alpha); err != nil {
			return err
		}
		kind = C.X5_SPATIAL_PROGRAM_WEIGHTED
	}
	if err := w.checkSpatialMaterialBudget(code); err != nil {
		return err
	}
	sharedCut := false
	if silvestris.X2() && part.currentProgram == nil && kind == C.X5_SPATIAL_PROGRAM_NONE {
		if extended, ok := sharedAlphaTest(code, sh.Alpha); ok {

			if err := w.checkSpatialMaterialBudget(extended); err == nil {
				code, sharedCut = extended, true
			} else if _, unsupported := err.(*nap.UnsupportedCurrent); !unsupported {
				return err
			}
		}
	}
	c := C.CString(code)
	var f C.x5_win_error
	var material unsafe.Pointer
	declared, err := w.prepareSpatialPartTarget(part, target)
	if err != nil {
		C.free(unsafe.Pointer(c))
		return err
	}
	if part.resident != nil {
		if kind != C.X5_SPATIAL_PROGRAM_NONE {
			part.mesh = C.x5_unit_mesh_data_bind_typed(part.resident.resource.native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, kind, &material, &f)
		} else {
			part.mesh = C.x5_unit_mesh_data_bind(part.resident.resource.native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, &material, &f)
		}
	} else if part.currentGenerated != nil {
		native, err := part.currentGenerated.nativeData()
		if err != nil {
			C.free(unsafe.Pointer(c))
			return err
		}
		part.mesh = C.x5_unit_mesh_data_bind(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, &material, &f)
	} else if part.currentSkin != nil {
		native, err := part.currentSkin.nativeData()
		if err != nil {
			C.free(unsafe.Pointer(c))
			return err
		}
		if kind != C.X5_SPATIAL_PROGRAM_NONE {
			part.mesh = C.x5_unit_mesh_data_bind_typed(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, kind, &material, &f)
		} else {
			part.mesh = C.x5_unit_mesh_data_bind(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, &material, &f)
		}
	} else if part.currentParticle != nil {
		native, err := part.currentParticle.nativeData()
		if err != nil {
			C.free(unsafe.Pointer(c))
			return err
		}
		if part.fixed != nil && kind != C.X5_SPATIAL_PROGRAM_NONE {
			part.mesh = C.x5_unit_mesh_data_bind_typed(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, kind, &material, &f)
		} else if part.fixed == nil && target.domain && target.profile == sourceDisplayMIXTypedADD && litParticleOneOne(sh) {
			if err = sourceDisplayOrdinaryOneOneCodePostcondition(code, sh.Alpha); err != nil {
				C.free(unsafe.Pointer(c))
				return err
			}
			part.mesh = C.x5_unit_mesh_data_bind_typed(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, C.X5_SPATIAL_PROGRAM_ONE_ONE_GREATER, &material, &f)
		} else if part.fixed == nil && target.domain && target.profile == sourceDisplayMIXTypedADD && spatialWeightedOutput(sh) {
			if err = checkSpatialWeightedCode(code, sh.Alpha); err != nil {
				C.free(unsafe.Pointer(c))
				return err
			}
			part.mesh = C.x5_unit_mesh_data_bind_typed(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, C.X5_SPATIAL_PROGRAM_WEIGHTED, &material, &f)
		} else {
			part.mesh = C.x5_unit_mesh_data_bind(native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, &material, &f)
		}
	} else if kind != C.X5_SPATIAL_PROGRAM_NONE {
		part.mesh = C.x5_unit_mesh_create_typed(w.native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, kind, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))), (*C.float)(unsafe.Pointer(unsafe.SliceData(uv))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.auxUV))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.normalSource))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.tangentSource))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.binormalSource))), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(indices))), C.size_t(len(indices)), &material, &f)
	} else {
		part.mesh = C.x5_unit_mesh_create(w.native, unsafe.Pointer(part.node), unsafe.Pointer(declared), tex.ref, c, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))), (*C.float)(unsafe.Pointer(unsafe.SliceData(uv))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.auxUV))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.normalSource))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.tangentSource))), (*C.float)(unsafe.Pointer(unsafe.SliceData(part.binormalSource))), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(indices))), C.size_t(len(indices)), &material, &f)
	}
	C.free(unsafe.Pointer(c))
	if part.mesh == nil {
		return fmt.Errorf("%s (shape %d, slot %d, profile %d, kind %d, particle %t, alpha %+v, textures %q)", C.GoString(&f.text[0]), sh.Object, slot, target.profile, kind, part.currentParticle != nil, sh.Alpha, sh.TextureFiles)
	}
	if _, err := w.spatialPartBindTarget(part); err != nil {
		return err
	}
	part.retainedProgramMesh = false
	if part.resident != nil && !part.resident.resource.sameNativeData(part) {
		return errors.New("draw binding replaced the cold SOURCE ArrayMesh allocation")
	}
	if part.currentGenerated != nil && !part.currentGenerated.sameNative(part.mesh) {
		return errors.New("generated draw binding replaced its physical native storage")
	}
	if part.currentSkin != nil && !part.currentSkin.sameNative(part.mesh) {
		return errors.New("ordinary CPU Skin binding replaced its physical native storage")
	}
	if part.currentParticle != nil && !part.currentParticle.sameNative(part.mesh) {
		return errors.New("particle draw binding replaced its physical native storage")
	}
	part.material = nodeRef(material)
	if sharedCut {
		s.set(part.material, "set_shader_parameter", alphaReferenceUniform, float64(float32(sh.Alpha.Threshold)/255))
		if s.err != nil {
			return s.err
		}
	}
	if part.currentProgram != nil && !part.currentProgram.same(part) {
		return errors.New("CURRENT Unit mesh did not bind its retained final Shader identity")
	}
	if part.resident != nil {
		if err := w.publishResidentTransform(part, part.resident.transform); err != nil {
			return err
		}
	}
	if part.bodyClass != 0 {
		s.set(part.material, "set_render_priority", relativeToLand(part.bodyClass, part.bodyPriority, priority))
	}
	for i, mip := range tex.levels {
		if C.x5_unit_mesh_mip(part.mesh, mip, C.int(i+1), &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
	}
	if slot >= 0 && strings.Contains(code, "uniform vec3 source_uv_x") {
		if part.currentParticle != nil || part.mapping != nil && part.mapping.retained {
			if part.mapping == nil {
				part.mapping = &spatialUV{slot: slot}
			}
			if err := updateCurrentSpatialReaderUV(&s, part.material, part.mapping, sh.Texturing.Textures[slot], "source"); err != nil {
				return err
			}
		} else if err := updateSpatialUV(&s, part, sh, slot); err != nil {
			return err
		}
	}
	part.visible = !sh.Hidden
	s.set(part.node, "set_visible", part.visible)
	part.alpha = 1
	if sh.Material != nil {
		part.alpha = sh.Material.Alpha
		if strings.Contains(code, "uniform float opacity") {
			s.set(part.material, "set_shader_parameter", "opacity", float64(part.alpha))
		}
	}
	if s.err != nil {
		return s.err
	}
	return nil
}
func (l *Land) animateFigures(seconds float64) error {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if l.units == nil {
		return nil
	}
	u := l.units
	u.elapsed += seconds
	if e := l.animateRoute(); e != nil {
		return e
	}
	if e := l.animateFeatures(float32(seconds)); e != nil {
		return e
	}
	if e := l.animatePlots(seconds); e != nil {
		return e
	}
	if e := l.animateTileArt(float32(seconds)); e != nil {
		return e
	}
	oldMin, oldMax := u.minY, u.maxY
	for _, a := range l.units.figures {
		if a.current != nil {
			continue
		}
		if a.clip == nil && !a.mesh.RequiresCamera() {
			continue
		}
		if err := l.bindFigureCamera(a); err != nil {
			return err
		}
		if err := l.advanceSpatialFigure(a, seconds); err != nil {
			return err
		}
		l.report.UnitPoseSamples++
	}

	for _, a := range u.cities {
		if err := l.sampleCityGlow(a); err != nil {
			return err
		}
	}
	if oldMin != u.minY || oldMax != u.maxY {
		return l.updateUnitCamera()
	}
	return nil
}

func (l *Land) advanceSpatialFigure(a *spatialFigure, seconds float64) error {
	if a.current != nil {
		return errors.New("CURRENT Unit cannot advance a renderer Playback clock")
	}
	a.elapsed += seconds
	var sampleErr error
	if a.layers != nil {
		sampleErr = a.layers.At(a.elapsed)
	} else if a.clip != nil {
		sampleErr = a.clip.At(a.elapsed)
	} else {
		sampleErr = a.mesh.Apply(nil)
	}
	if sampleErr != nil {
		return sampleErr
	}
	return l.updateSpatialParts(a)
}
func (l *Land) updateSpatialParts(a *spatialFigure) error {
	s := scene{w: l.window}

	for i := range a.parts {
		part := &a.parts[i]
		if part.mesh == nil {
			continue
		}
		sh := &a.mesh.Shapes[i]
		if part.visible == sh.Hidden {
			part.visible = !sh.Hidden
			s.set(part.node, "set_visible", part.visible)
		}
		if !part.visible {
			continue
		}
		if part.unitMech != nil {
			if err := l.updateUnitMechMaterial(&s, sh, part, a.src.PrimaryColor); err != nil {
				return err
			}
		}
		if part.mapping != nil {
			if err := updateSpatialUV(&s, part, sh, part.mapping.slot); err != nil {
				return err
			}
		}
		if part.unitMech == nil && sh.Material != nil && sh.Material.Alpha != part.alpha {
			part.alpha = sh.Material.Alpha
			s.set(part.material, "set_shader_parameter", "opacity", float64(part.alpha))
		}
		if s.err != nil {
			return s.err
		}
		moved := convertPositions(a.src, sh, part.points, l)

		if part.currentLight != nil && part.normalSource != nil && part.unitMech == nil {
			if len(sh.Normals) != len(part.normalSource) {
				return errors.New("animated figure lost its normal stream")
			}
			for j, n := range sh.Normals {
				normal := [3]float32{n.X, n.Y, n.Z}
				if normal != part.normalSource[j] {
					moved = true
					part.normalSource[j] = normal
				}
			}
			if moved {
				slot := 0
				if part.mapping != nil {
					slot = part.mapping.slot
				} else if sh.Texturing == nil {
					slot = -1
				}
				if err := uploadSpatialDeformed(part, sh, slot); err != nil {
					return err
				}
			}
			continue
		}
		if !moved {
			continue
		}
		var e C.x5_win_error
		if C.x5_unit_mesh_update(part.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))), C.size_t(len(part.points)), &e) == 0 {
			return errors.New(C.GoString(&e.text[0]))
		}
	}
	return s.err
}
func (f *spatialFigure) release(w *Window, detach bool) {
	if f.current != nil {
		f.current.dropSpare(w, detach)
		f.current.releaseTargets()
	}
	for i := range f.parts {
		p := &f.parts[i]

		p.rigidPose.releaseRow()
		p.skinStream.release()
		p.displayPending, p.displayInstance = false, 0
		if p.currentGenerated != nil {
			p.currentGenerated.release()
			p.currentGenerated = nil
		}
		if p.currentSkin != nil {
			p.currentSkin.release()
			p.currentSkin = nil
		}
		if p.currentParticle != nil {
			p.currentParticle.release()
			p.currentParticle = nil
		}
		if p.mesh != nil {
			C.x5_unit_mesh_drop(p.mesh)
			p.mesh = nil
			p.retainedProgramMesh = false
			p.material = nil
			p.currentAuxiliaryMipBindings = [3]int{}
			p.currentEnvironment = nil
			p.currentDecals = nil
			p.currentLight = nil
			p.sceneStage = nap.CurrentSkinStageUnknown
			p.unitMech = nil
		}
		if detach && p.node != nil {
			C.x5_scene_destroy(w.native, unsafe.Pointer(p.node))
			p.node = nil
		}
	}
}
func (u *unitScene) close() {
	if u == nil {
		return
	}
	u.skinGroups.close()
	u.buffers.pages.close()
	u.currentRawDraw.Clear()
	u.overlays.figure.release(nil, false)
	for _, actor := range u.yields.actors {
		actor.release(nil, false)
	}
	u.yields = yieldScene{}
	u.selection.close(nil, false)
	u.marks.release(nil, false)
	u.routes.release(nil, false)
	u.rivers.release(nil, false)
	u.planes.release(nil, false)
	for _, n := range u.culture.nodes {
		n.figure.release(nil, false)
	}
	clear(u.culture.nodes)
	for _, a := range u.figures {
		a.release(nil, false)
	}
	u.roster = nil
	clear(u.figures)
	for _, a := range u.indicators {
		_ = a.release(nil)
	}
	clear(u.indicators)
	_ = u.strategy.release(nil)
	for _, a := range u.cities {
		_ = a.release(nil)
	}
	clear(u.cities)
	for _, n := range u.structures {
		n.figure.release(nil, false)
	}
	clear(u.structures)
	for _, a := range u.fxCities {
		a.release(nil, false)
	}
	clear(u.fxCities)
	for _, f := range u.flags {
		f.release(nil, false)
	}
	clear(u.flags)
	for _, n := range u.plotOwners {
		if n.current != nil {
			n.current.release(nil)
		}
		releasePlotModels(n.models, nil)
		n.joined.figure.release(nil, false)
	}
	clear(u.plotOwners)
	for _, n := range u.walls {
		n.close(nil)
	}
	clear(u.walls)
	for _, a := range u.features {
		a.release(nil, false)
	}
	clear(u.features)
	for _, t := range u.tiles {
		t.figure.release(nil, false)
	}
	clear(u.tiles)
	u.animatedTiles, u.animatedTilesKnown = nil, false

	u.fog, u.fogState = nil, nil
}

func (l *Land) PlaceMovingFigure(id uint64, member int, pose formation.Figure, running bool) error {
	if l.units == nil {
		return nil
	}
	actor := l.units.figures[figureKey{serial: id, member: member}]
	if actor == nil || !actor.kept {
		return nil
	}
	if actor.current != nil {
		return errors.New("CURRENT Unit cannot consume the legacy TravelScene queue")
	}
	for i, wrap := range [2]bool{l.report.WrapX, l.report.WrapY} {
		if !wrap {
			continue
		}
		extent := float32([2]int{l.report.Width, l.report.Height}[i]) * actor.src.PlotSize
		value := pose.Point[i]
		if value >= extent/2 {
			pose.Point[i] -= extent
		} else if value < -extent/2 {
			pose.Point[i] += extent
		}
	}
	if relief, _ := l.source.LightingSource(); relief != nil {
		z, err := relief.HeightAt([3]float32{pose.Point[0], pose.Point[1], 0}, true)
		if err != nil {
			return err
		}
		pose.Point[2] = z
	}
	if err := l.unitTravelAction(actor, running); err != nil {
		return err
	}
	actor.src.Point, actor.src.Yaw = pose.Point, pose.Yaw
	return l.placeFigure(actor)
}

func (l *Land) unitTravelAction(a *spatialFigure, running bool) error {
	if a.running == running {
		return nil
	}
	a.running = running
	next := a.rest
	if running {
		var chosen clipResult
		for _, id := range a.src.MoveSequences {
			if id < 0 {
				break
			}
			chosen = l.window.groundClip(a.src.KFM, a.resource, uint16(id))
			if !chosen.absent {
				break
			}
		}
		if chosen.clip == nil {
			if chosen.issue == "" {
				chosen.issue = "MOVE path needs its source animation operator"
			}
			l.report.LastUnitRunIssue = chosen.issue
			return nil
		}
		next = chosen.clip
		if next != a.active {
			l.report.UnitRunStarts++
			l.report.LastUnitRunKF = chosen.kf.SHA256
		}
	} else if a.active != a.rest {
		l.report.UnitRunReturns++
	}
	if a.active == next {
		return nil
	}
	var err error
	if next == nil {
		a.clip = nil
	} else {
		a.clip, err = next.OnPose(a.mesh)
		if err != nil {
			return err
		}
	}
	a.active = next
	a.elapsed = 0
	return l.advanceSpatialFigure(a, 0)
}
