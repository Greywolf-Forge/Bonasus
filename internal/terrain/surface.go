package terrain

import (
	"bonasusx5/internal/async"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"slices"
	"sync"
)

type Variant struct{ Slot, Rotation int }
type Material struct {
	Type, Tag, Diffuse, Grid, Detail string
	Order                            int
	Alpha                            bool
	Blend                            [15][]Variant
}
type Tile struct {
	Kind, Terrain         int
	Water, Lake           bool
	NorthRiver, WestRiver bool
}
type Surface struct {
	fogEffect           *nap.CurrentEffectObservation
	sceneLight          *nap.CurrentLightCapture
	display             presentation.MapDisplay
	initialAlpha        bool
	culture             *CultureBorders
	gridMode            bool
	walls               WallScene
	bridges             BridgeScene
	marks               *PlotMarks
	captureBase         bool
	captureFog          bool
	yieldSymbols        *YieldLayer
	plotBodies          []*PlotBody
	plotRequests        []*PlotRegionRequest
	forestDefaultRadius float32
	plotCircleView      PlotCircleView
	plotCircleJournal   *async.Journal[PlotCircleChange]
	plotCircleMark      uint64
	features            []FeatureInstance
	routes              []RouteInstance
	rivers              []RiverInstance
	riverDeltas         map[ArtPoint]bool
	riverArt            RiverArt
	tileArt             []TileInstance
	planes              *PlaneSet
	water               *WaterMaterial
	detailScale         [2]float32
	fog                 *presentation.Visibility

	settledFog        func() (*image.NRGBA, error)
	relief            *Relief
	heightUnavailable string
	tiles             []Tile
	materials         []Material
	hill, peak        int
}

func NewSurface(fog *presentation.Visibility, tiles []Tile, materials []Material) (*Surface, error) {
	if fog == nil {
		return nil, errors.New("terrain needs an active SDK perspective")
	}
	size := fog.Size()
	if len(tiles) != size.X*size.Y {
		return nil, errors.New("terrain and perspective dimensions disagree")
	}
	s := &Surface{fog: fog, settledFog: sync.OnceValues(fog.SettledFog), tiles: slices.Clone(tiles), materials: slices.Clone(materials), hill: -1, peak: -1}
	for i := range s.materials {
		m := &s.materials[i]
		for j, v := range m.Blend {
			m.Blend[j] = slices.Clone(v)
		}
		switch m.Type {
		case "TERRAIN_HILL":
			s.hill = i
		case "TERRAIN_PEAK":
			s.peak = i
		}
	}
	for i, v := range tiles {
		if v.Terrain < 0 || v.Terrain >= len(materials) || v.Kind < 0 || v.Kind > 3 {
			return nil, fmt.Errorf("invalid native terrain at plot %d", i)
		}
	}
	return s, nil
}

func (s *Surface) ForMinimapBase() *Surface {
	v := s.WithCaptureFog()
	v.captureBase = true
	v.planes = nil
	v.yieldSymbols = nil
	v.culture = nil
	v.marks = nil
	v.gridMode = false
	return v
}

func (s *Surface) ForGlobeBase() *Surface {
	v := s.ForMinimapBase().WithTileArt(s.tileArt)
	v.fogEffect = nil
	v.walls = WallScene{}
	v.bridges = BridgeScene{}
	v.plotBodies = nil
	for _, b := range s.plotBodies {
		if fog, ok := s.fog.AtPlot(b.At.X, b.At.Y); ok && fog != 0 && b.Published != nil {
			v.plotBodies = append(v.plotBodies, b)
		}
	}
	v.plotRequests = nil
	v.plotCircleJournal = nil
	v.plotCircleView = PlotCircleView{}
	if w := s.water; w != nil {
		v.water = &WaterMaterial{Base: w.Base, Coast: w.Coast, Scale: w.Scale, U: w.U, V: w.V, Alpha: w.Alpha}
	}
	return v
}

func (s *Surface) WithMapDisplay(display presentation.MapDisplay) *Surface {
	if s.display == display {
		return s
	}
	v := *s
	v.display = display
	return &v
}
func (s *Surface) MapDisplay() presentation.MapDisplay { return s.display }

func (s *Surface) WithGrid(on bool) *Surface {
	on = on && !s.captureBase
	if s.gridMode == on {
		return s
	}
	v := *s
	v.gridMode = on
	return &v
}

func (s *Surface) WithInitialAlpha(v bool) *Surface {
	if s.initialAlpha == v {
		return s
	}
	out := *s
	out.initialAlpha = v
	return &out
}
func (s *Surface) TerrainBodyClass(ordinary int) int {
	if s.initialAlpha {
		return 1
	}
	return ordinary
}

func (s *Surface) SelectionClass(belowWater bool) int {
	if !belowWater {
		return 19
	}
	if s.initialAlpha {
		return -1
	}
	return 4
}

func (s *Surface) GridMode() bool { return s.gridMode }

func (s *Surface) WithCaptureFog() *Surface { v := *s; v.captureFog = true; return &v }
func (s *Surface) IsMinimapBase() bool      { return s.captureBase }
func (s *Surface) includesPlot(x, y int) bool {
	state, ok := s.fog.AtPlot(x, y)
	return ok && (s.captureFog || state != 0)
}

func (s *Surface) readSettledFog() (*image.NRGBA, error) {
	if s.settledFog == nil {
		return s.fog.SettledFog()
	}
	return s.settledFog()
}

func (s *Surface) FogTexture() (*image.NRGBA, error) {
	if s.captureFog {
		return s.fog.CaptureFog()
	}
	raster, err := s.readSettledFog()
	if err != nil {
		return nil, err
	}
	out := *raster
	out.Pix = slices.Clone(raster.Pix)
	return &out, nil
}

func (s *Surface) OverlayCounts(area image.Rectangle) (routes, rivers int) {
	for _, r := range s.routes {
		if image.Pt(r.At.X, r.At.Y).In(area) {
			routes++
		}
	}
	for _, r := range s.rivers {
		if image.Pt(r.At.X, r.At.Y).In(area) {
			rivers++
		}
	}
	return
}

func (s *Surface) Fog() *presentation.Visibility { return s.fog }

func (s *Surface) TileSHA256() string {
	h := sha256.New()
	var pair [8]byte
	for _, tile := range s.tiles {
		binary.LittleEndian.PutUint32(pair[:4], uint32(tile.Kind))
		binary.LittleEndian.PutUint32(pair[4:], uint32(tile.Terrain))
		h.Write(pair[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Surface) TileAtWorld(point [2]float32) (Tile, bool) {
	x, y, ok := s.worldPlot(point)
	if !ok {
		return Tile{}, false
	}
	return s.tiles[y*s.fog.Size().X+x], true
}

func (s *Surface) worldPlot(point [2]float32) (int, int, bool) {
	if s.relief == nil {
		return 0, 0, false
	}
	wx, wy := s.fog.Wrapping()
	size := s.fog.Size()
	axis := func(v float32, n int, wrap bool) int {
		extent := float32(n) * s.relief.size
		scaled := float32(float32(v+extent*.5)/extent) * float32(n)
		if !finite(scaled) || float64(scaled) < -2147483648 || float64(scaled) >= 2147483648 {
			return -1
		}
		i := int(scaled)
		if i == -2147483647 {
			return -1
		}
		return sdkCoord(i, n, wrap)
	}
	x, y := axis(point[0], size.X, wx), axis(point[1], size.Y, wy)
	return x, y, x >= 0 && x < size.X && y >= 0 && y < size.Y
}

func (s *Surface) NearRiver(p [2]float32, clearance float32) bool {
	x, y, ok := s.worldPlot(p)
	if !ok {
		return false
	}
	size := s.fog.Size()
	unit := s.relief.size
	center := func(index, n int) float32 {
		extent := float32(n) * unit
		return float32(index)*extent/float32(n) - .5*extent + .5*unit
	}
	dx, dy := p[0]-center(x, size.X), p[1]-center(y, size.Y)
	limit := unit*.5 - clearance
	t := s.tiles[y*size.X+x]
	if t.NorthRiver && dy < -limit || t.WestRiver && dx > limit {
		return true
	}
	wx, wy := s.fog.Wrapping()
	north, west := sdkCoord(y+1, size.Y, wy), sdkCoord(x-1, size.X, wx)
	return north >= 0 && north < size.Y && dy > limit && s.tiles[north*size.X+x].NorthRiver ||
		west >= 0 && west < size.X && dx < -limit && s.tiles[y*size.X+west].WestRiver
}

func (s *Surface) WithSceneLight(light *nap.CurrentLightCapture) *Surface {
	if s.sceneLight == light {
		return s
	}
	out := *s
	out.sceneLight = light
	return &out
}

func (s *Surface) SceneLight() *nap.CurrentLightCapture {
	if s == nil {
		return nil
	}
	return s.sceneLight
}
