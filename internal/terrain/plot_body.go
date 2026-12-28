package terrain

import (
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"fmt"
	"iter"
	"slices"
)

type PlotRegionRequest struct {
	Serial uint64
	Point  [2]float32
	Radius float32
	City   bool
	Local  bool
	Seed   uint32
}
type PlotRegionReply struct {
	Request *PlotRegionRequest
	Circles []lsystem.Circle
}

type PlotOmittedRepresentation struct {
	Source, AssetSHA256, Receiver, Operation string
	Record                                   int32
}

type PlotLayout struct {
	Omitted                                       []PlotOmittedRepresentation `json:",omitempty"`
	Current                                       *PlotCurrent                `json:"-"`
	ParentNodes                                   bool                        `json:",omitempty"`
	ParentContour                                 bool                        `json:",omitempty"`
	Joined                                        []*PlotBatch                `json:",omitempty"`
	Cuts                                          []lsystem.Circle            `json:",omitempty"`
	Placed                                        []PlotAsset                 `json:",omitempty"`
	Placement                                     *lsystem.PlotPlacement      `json:",omitempty"`
	CropArea                                      int32                       `json:",omitempty"`
	Fallback                                      []PlotAsset                 `json:",omitempty"`
	Goals                                         lsystem.PlotGoals
	Bonus, Improvement                            int
	BonusType, ImprovementType                    string
	BonusImproved, BonusWorked, ImprovementWorked bool
	Dirty, StateDifferent                         bool
}

type PlotDeparture struct {
	Start    float64
	Duration float32
	Actions  map[string]*nap.PlotAction `json:"-"`
}

type PlotBody struct {
	Host                     *PlotHostState `json:"-"`
	ParentFlags, GroundFlags uint32

	ParentDescriptor, GroundDescriptor lsystem.SceneBound
	ParentBound, GroundBound           lsystem.SceneBound
	RegionRequest                      *PlotRegionRequest `json:"-"`
	Departure                          *PlotDeparture     `json:",omitempty"`
	UnitLight                          string
	Preparing                          *PlotLayout `json:",omitempty"`
	Published                          *PlotLayout `json:",omitempty"`
	Deferred                           string      `json:",omitempty"`
	Frozen                             bool
	Layout                             PlotLayout
	Generation                         uint64
	Serial, Ground                     uint64
	At                                 ArtPoint
	Point                              [3]float32
	PlotSize, Rate                     float32
	ParentClass, GroundClass           int
	Definition                         string
}

type PlotHostState struct {
	AnimationDisabled     bool
	TextReceiverReady     bool
	TextCallbacksDisabled bool
	Sun                   *nap.CurrentLightCapture
	UnitLight             *nap.CurrentLightCapture
	MechLight             *nap.CurrentLightCapture
}

func (b *PlotBody) BeginLayoutRandom(stream *graphicscrt.Stream) uint32 {
	if b.Layout.Bonus < 0 && b.Layout.Improvement < 0 {
		return 0
	}
	return uint32(stream.First(graphicscrt.Coordinate(b.At.X, b.At.Y))) % 32767
}

func (v *PlotLayout) modelSlots() [3][]PlotAsset {
	cut := len(v.Placed)
	for i, a := range v.Placed {
		if a.Piece != nil && a.Piece.Batch {
			cut = i
			break
		}
	}
	return [3][]PlotAsset{v.Placed[:cut], v.Fallback, v.Placed[cut:]}
}

func (v *PlotLayout) ModelsInAttachmentOrder() []PlotAsset {
	if len(v.Placed) == 0 {
		return v.Fallback
	}
	if len(v.Fallback) == 0 {
		return v.Placed
	}
	slots := v.modelSlots()
	models := make([]PlotAsset, 0, len(v.Placed)+len(v.Fallback))
	for _, rows := range slots {
		models = append(models, rows...)
	}
	return models
}

func (v *PlotLayout) WithMarkerCuts(dst []lsystem.Circle) []lsystem.Circle {
	if v.Current != nil {
		return v.Current.Parent.CutTrees().AppendCircles(dst)
	}
	for _, rows := range v.modelSlots() {
		for _, a := range rows {
			dst = a.RegisteredCuts().AppendCircles(dst)
		}
	}
	return dst
}

func (v PlotLayout) Clone() PlotLayout {
	v.Omitted = slices.Clone(v.Omitted)
	v.Fallback = slices.Clone(v.Fallback)
	v.Placed = slices.Clone(v.Placed)
	v.Cuts = slices.Clone(v.Cuts)
	v.Joined = slices.Clone(v.Joined)
	v.Goals.Required = slices.Clone(v.Goals.Required)
	v.Goals.Extra = slices.Clone(v.Goals.Extra)
	v.Goals.MissingExtra = slices.Clone(v.Goals.MissingExtra)
	return v
}
func (b PlotBody) Clone() PlotBody {
	if b.Preparing != nil {
		v := b.Preparing.Clone()
		b.Preparing = &v
	}
	if b.Published != nil {
		v := b.Published.Clone()
		b.Published = &v
	}
	b.Layout = b.Layout.Clone()
	return b
}
func (s *Surface) WithPlotBodies(bodies []PlotBody) *Surface {
	v := *s
	v.plotBodies = nil
	v.plotRequests = nil
	if len(bodies) != 0 {
		v.plotBodies = make([]*PlotBody, 0, len(bodies))
	}
	for _, b := range bodies {
		if q := b.RegionRequest; q != nil && !q.Local {
			v.plotRequests = append(v.plotRequests, q)
		}
		b = b.Clone()
		v.plotBodies = append(v.plotBodies, &b)
	}
	return &v
}

func (s *Surface) PlotOwnerRows() iter.Seq2[int, *PlotBody] {
	return func(yield func(int, *PlotBody) bool) {
		for i, b := range s.plotBodies {
			if !yield(i, b) {
				return
			}
		}
	}
}

func (s *Surface) WithPlotBody(at int, body PlotBody, hosts map[int]PlotHostState) *Surface {
	v := *s
	v.plotBodies = slices.Clone(s.plotBodies)
	for i, host := range hosts {
		row := *v.plotBodies[i]
		row.Host = &host
		v.plotBodies[i] = &row
	}
	body = body.Clone()
	if at == len(v.plotBodies) {
		v.plotBodies = append(v.plotBodies, &body)
	} else {
		v.plotBodies[at] = &body
	}
	v.plotRequests = nil
	for _, b := range v.plotBodies {
		if q := b.RegionRequest; q != nil && !q.Local {
			v.plotRequests = append(v.plotRequests, q)
		}
	}
	return &v
}

func (s *Surface) PlotRegionRequests() []*PlotRegionRequest { return slices.Clone(s.plotRequests) }

func (s *Surface) PlotBodies() []PlotBody {
	var out []PlotBody
	for _, b := range s.plotBodies {
		if fog, ok := s.fog.AtPlot(b.At.X, b.At.Y); ok && fog != 0 {
			out = append(out, b.Clone())
		}
	}
	return out
}

func (s *Surface) PlotOwners() []PlotBody {
	out := make([]PlotBody, len(s.plotBodies))
	for i, body := range s.plotBodies {
		out[i] = body.Clone()
	}
	return out
}

type PlotOwnerIdentity struct {
	Serial, Generation uint64
	Current            *PlotCurrent
}

func (s *Surface) PlotOwnerIdentities() iter.Seq[PlotOwnerIdentity] {
	return func(yield func(PlotOwnerIdentity) bool) {
		for i := range s.plotBodies {
			b := s.plotBodies[i]
			id := PlotOwnerIdentity{Serial: b.Serial, Generation: b.Generation}
			if b.Published != nil {
				id.Current = b.Published.Current
			}
			if !yield(id) {
				return
			}
		}
	}
}

func InitialAlpha(width, height int, wx, wy bool, tiles []Tile, materials []Material) (bool, error) {
	if width <= 0 || height <= 0 || len(tiles)/width != height || len(tiles)%width != 0 {
		return false, fmt.Errorf("initial terrain extent %dx%d", width, height)
	}
	s := Surface{tiles: tiles, materials: materials}
	for _, t := range tiles {
		if t.Terrain < 0 || t.Terrain >= len(materials) {
			return false, fmt.Errorf("initial terrain material %d", t.Terrain)
		}
	}
	alpha := false
	var scratch [4]layer
	for y := 0; y <= height; y++ {
		for x := 0; x <= width; x++ {
			for _, l := range s.ordinaryAt(x, y, wx, wy, width, height, scratch[:]) {
				m := materials[l.id]
				if m.Tag == "" || m.Diffuse == "" {
					return false, fmt.Errorf("missing initial terrain metadata %d", l.id)
				}
				alpha = alpha || m.Alpha
			}
		}
	}
	return alpha, nil
}
