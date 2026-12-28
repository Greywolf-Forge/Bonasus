//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"runtime/metrics"
	"sync/atomic"
	"time"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type frameSample struct {
	PrepareGlobe             bool                    `json:",omitempty"`
	GlobePhase               presentation.GlobePhase `json:",omitempty"`
	CarriedPanX, CarriedPanY float64                 `json:",omitempty"`
	displayCameraSample

	SceneQueueNS, SceneBeginNS, ScenePublicationNS, SceneFinishNS int64

	SceneCameraNS int64 `json:",omitempty"`
	ZoomCoverage  bool  `json:",omitempty"`

	QueuedInputPolls int              `json:",omitempty"`
	QueuedInputNS    int64            `json:",omitempty"`
	Resident         []residentSample `json:",omitempty"`
	WaitForTurnBegin bool             `json:",omitempty"`

	DrawPlotNS, DrawUnitNS, DrawWaterNS                            int64
	NativeIteration                                                *profileNativeIteration `json:",omitempty"`
	HUDTree                                                        string                  `json:",omitempty"`
	HUDReplacement                                                 string                  `json:",omitempty"`
	HUDRetainedPortraitViews                                       int                     `json:",omitempty"`
	HUDRetainedActors                                              int                     `json:",omitempty"`
	HUDDrawNS                                                      int64
	CameraBearing                                                  float32 `json:",omitempty"`
	CameraFocusZ, CameraOpticalAxisY, CameraRightY                 float32 `json:",omitempty"`
	CameraX, CameraY, Zoom                                         float32
	PhysicalMain                                                   bool `json:",omitempty"`
	MainTarget, MainEye                                            [3]float64
	CameraAtNS                                                     int64
	CameraInputStartNS                                             int64
	CameraBeforeX, CameraBeforeY, ZoomBefore                       float32
	CanvasBuilds                                                   uint64
	LocalTurn                                                      bool
	StartNS, WorkNS, ThreadCPUNS                                   int64
	WorldNS, HUDNS, AnimationCameraNS, StepNS, EngineIterationNS   int64
	CursorNS, MinimapNS, PointerNS, ObserveNS, BackendReadNS       int64
	MinimapReadNS, MinimapPublishNS, MinimapCloseNS, MinimapDrawNS int64
	MinimapDraw                                                    string `json:",omitempty"`
	MinimapWidth, MinimapHeight                                    int    `json:",omitempty"`
	UnitRunStarts, UnitRunReturns, UnitPoseSamples                 uint64
	WorldRevision, HUDRevision                                     uint64
	Turn                                                           int
	Draw                                                           window.DrawProgress
	Backend                                                        window.BackendSample

	DrawEndNS int64

	UnitPaletteStep                              bool  `json:",omitempty"`
	UnitPaletteStepStartNS, UnitPaletteStepEndNS int64 `json:",omitempty"`

	UnitFramePostedIncarnation    uint32
	UnitFramePostedOrdinal        uint64
	UnitFramePublishedIncarnation uint32
	UnitFramePublishedOrdinal     uint64
}

type profilePointerMove struct {
	Unit          session.UnitRef
	Before, After session.UnitPosition
	Messages      int
	AtNS          int64
}
type profilePointer struct {
	Button, ClientX, ClientY int
	Down                     bool
	Move                     *profilePointerMove `json:",omitempty"`
}
type profileEvent struct {
	Kind         string
	Key          string `json:",omitempty"`
	Down         bool   `json:",omitempty"`
	AtNS, WaitNS int64
	Pointer      *profilePointer `json:",omitempty"`
}

type plotSoundRequestSample struct {
	StartNS, WallNS int64
}

type unitFrameTiming struct {
	Ordinal     uint64
	ThreadCPUNS int64
	PlotCalls   int
	PlotNS      int64
}

type simulationSample struct {
	UnitTiming      *unitFrameTiming `json:",omitempty"`
	Kind            string
	StartNS, WallNS int64
	Turn            int
	LocalTurn       bool
	UnitPublication *profileUnitPublication    `json:",omitempty"`
	RendererCall    *profileRendererRetirement `json:",omitempty"`
}

type profileUnitPublication struct {
	Incarnation                       uint32
	Ordinal                           uint64
	Delta                             float32
	RenderInterfaceOnly, CaptureWorld bool
	Views, Draws, PartialMessages     int
	FirstPartial                      string `json:",omitempty"`
	Bodies                            []profileUnitBody
	DrawViews                         []profileUnitDrawView   `json:",omitempty"`
	FlagDrawViews                     []profileFlagDrawView   `json:",omitempty"`
	ParentDrawViews                   []profileParentDrawView `json:",omitempty"`
	EffectDrawViews                   []profileEffectDrawView `json:",omitempty"`
	OrdinaryEffectsComplete           bool
	GeneratedRoots                    []presentation.GeneratedModelRootIdentity `json:",omitempty"`
}

type profileUnitDrawView struct {
	Segment             int
	SourceKey           int32
	ViewIndex           int
	Serial, Generation  uint64
	MemberOrdinal       int
	ViewOrdinal         int
	View                nap.CurrentView
	Source              string
	AssetRef            nap.AssetRef
	Shadow              bool
	Packet              bool
	PacketRows          int
	PacketNamedSkinRows int `json:",omitempty"`
	Legacy              bool
}

type profileFlagDrawView struct {
	Segment               int
	SourceKey             int32
	ViewIndex             int
	Serial, FlagSerial    uint64
	UnitRevision          uint64
	Packet, Legacy        bool
	PacketRows            int
	PacketTailError       string `json:",omitempty"`
	FailedOccurrenceKnown bool
	FailedOccurrence      nap.CurrentDrawObject
}

type profileParentDrawView struct {
	Segment             int
	SourceKey           int32
	ViewIndex           int
	Serial, Generation  uint64
	Role                presentation.UnitCurrentParentRole
	RenderClass         int32
	Root                int
	Packet, Legacy      bool
	PacketGeometry      int
	PacketRows          int
	PacketEmpty         bool   `json:",omitempty"`
	PacketDrawError     string `json:",omitempty"`
	LegacyGeometryCount int    `json:",omitempty"`
	LegacyViewCount     int    `json:",omitempty"`
}

type profileEffectDrawView struct {
	Segment               int
	SourceKey             int32
	ViewIndex             int
	Serial, Generation    uint64
	GeneratedRoot         presentation.GeneratedModelRootIdentity
	RenderClass           int32
	EffectSourceKey       int32
	DrawFlag              bool
	ModelWorld            lsystem.DefinitionTransform
	RootView              nap.CurrentView
	Packet, Legacy        bool
	PacketRows            int
	PacketTailError       string `json:",omitempty"`
	FailedOccurrenceKnown bool
	FailedOccurrence      nap.CurrentDrawObject
}

type profileUnitBody struct {
	Serial, Generation, Frame uint64
	Issue                     string `json:",omitempty"`
	Members                   []profileUnitMember
}
type profileUnitMember struct {
	Ordinal        int
	Flags          uint32
	Path           int32
	Time, PoseTime float32
	Visible, Cold  bool
	Views, Draws   int

	PacketViews, PacketRows, LegacyViews int
	Issue                                string `json:",omitempty"`
}

type loadingFrameSample struct {
	UnitDraw                                                        *window.UnitDrawAttempt `json:",omitempty"`
	NativeIteration                                                 *profileNativeIteration `json:",omitempty"`
	Phase                                                           string
	WorldRevision                                                   uint64
	StartNS, WorldNS, StepNS, IterationNS                           int64
	Required                                                        uint64
	Draw                                                            window.DrawProgress
	HUDRevision                                                     uint64
	HUDTree                                                         string `json:",omitempty"`
	HUDReplacement                                                  string `json:",omitempty"`
	HUDNS, HUDDrawNS                                                int64
	MinimapReadNS, MinimapPublishNS, MinimapDrawNS, MinimapUploadNS int64
	MinimapActive, MinimapQueued                                    int
	ReleaseRequired                                                 uint64
	InputReleased                                                   bool
	FirstOuterFrame                                                 bool
}

type runtimeCounters struct {
	CgoCalls                 int64
	AllocBytes, AllocObjects uint64
}

func readRuntimeCounters() runtimeCounters {
	s := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}, {Name: "/gc/heap/allocs:objects"}}
	metrics.Read(s)
	return runtimeCounters{runtime.NumCgoCall(), s[0].Value.Uint64(), s[1].Value.Uint64()}
}

type runtimeWindowStart struct {
	Counters runtimeCounters
	BoundsNS [2]int64
}

type unitDrawReadyReceipt struct {
	Sample      int
	AtNS        int64
	Incarnation uint32
	Ordinal     uint64
	Drawn       int64
}

type profileUnitGeometryBody struct {
	Unit                      session.UnitRef
	Type                      string
	Incarnation               uint32
	Serial, Generation, Frame uint64
	Members                   []profileUnitGeometryMember
}
type profileUnitGeometryMember struct {
	Ordinal, MeshGroup int
	Visible, Cold      bool
}

type frameProfile struct {
	lastDraw                 uint64
	lastDrawNS               int64
	SlowDraws                []slowDrawInterval      `json:",omitempty"`
	BetweenFrames            []residentSample        `json:",omitempty"`
	NativeIterations         bool                    `json:",omitempty"`
	LastNativeAttempt        *profileNativeIteration `json:",omitempty"`
	LastReachedNativeAttempt *profileNativeIteration `json:",omitempty"`
	exitAfter                bool
	Schema                   int

	Uncapped                 bool
	UnitPalettes             bool                    `json:",omitempty"`
	UnitVisibility           bool                    `json:",omitempty"`
	UnitJournal              bool                    `json:",omitempty"`
	UnitJournalRows          []profileUnitJournalRow `json:",omitempty"`
	RequireUnitDrawReady     bool
	UnitDrawReady            *unitDrawReadyReceipt `json:",omitempty"`
	Map, Adapter             string
	Width, Height, Requested int
	Frames                   []frameSample
	LoadingFrames            []loadingFrameSample `json:",omitempty"`
	Input                    []profileEvent
	Simulation               []simulationSample
	PlotSoundRequests        []plotSoundRequestSample `json:",omitempty"`
	Before, After            runtimeCounters
	LiveStart                *runtimeWindowStart `json:",omitempty"`
	ElapsedNS                int64
	MonotonicStartBoundsNS   [2]int64
	PresentationError        string `json:",omitempty"`

	LastUnitDraw          window.UnitDrawWork
	LastCompleteUnitFrame *window.UnitDrawAttempt   `json:",omitempty"`
	FirstUnitFailure      *window.UnitDrawAttempt   `json:",omitempty"`
	UnitGeometryBodies    []profileUnitGeometryBody `json:",omitempty"`

	LastWorldFlags            []window.WorldFlagReport `json:",omitempty"`
	WorldFlagObservationError string                   `json:",omitempty"`

	file        *os.File
	start, stop time.Time
	active      atomic.Bool

	readyUnitIncarnation  uint32
	readyUnitOrdinal      uint64
	readyUnitObservations int
}

func openFrameProfile(dir, name string, count, width, height int, w *window.Window) (*frameProfile, error) {
	if dir == "" {
		return nil, nil
	}
	adapter, err := w.Adapter()
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, "world-*.json")
	if err != nil {
		return nil, err
	}
	return &frameProfile{Schema: 1, Map: name, Adapter: adapter, Requested: count, Width: width, Height: height, file: f,
		UnitVisibility:   os.Getenv("X5_TRACE_UNIT_VISIBILITY") == "1",
		UnitJournal:      os.Getenv("X5_TRACE_UNIT_JOURNAL") == "1",
		NativeIterations: os.Getenv("X5_TRACE_NATIVE_ITERATION") == "1"}, nil
}

func (p *frameProfile) begin() (time.Time, int64, error) {
	if p.start.IsZero() {
		p.Before = readRuntimeCounters()
		lo, err := platform.MonotonicNS()
		if err != nil {
			return time.Time{}, 0, err
		}
		start := time.Now()
		hi, err := platform.MonotonicNS()
		if err != nil {
			return time.Time{}, 0, err
		}
		p.start = start
		p.MonotonicStartBoundsNS = [2]int64{lo, hi}
		p.active.Store(true)
	}
	cpu, err := platform.ThreadCPU()
	return time.Now(), cpu, err
}

func (p *frameProfile) beginLive() {
	if p.LiveStart != nil {
		return
	}
	lo := time.Since(p.start).Nanoseconds()
	counters := readRuntimeCounters()
	hi := time.Since(p.start).Nanoseconds()
	p.LiveStart = &runtimeWindowStart{Counters: counters, BoundsNS: [2]int64{lo, hi}}
}

func (p *frameProfile) simStart() time.Time {
	if p != nil && p.active.Load() {
		return time.Now()
	}
	return time.Time{}
}
func (p *frameProfile) simEnd(kind string, start time.Time, turn int, local bool) *simulationSample {
	if start.IsZero() || !p.active.Load() {
		return nil
	}
	p.Simulation = append(p.Simulation, simulationSample{Kind: kind,
		StartNS: start.Sub(p.start).Nanoseconds(), WallNS: time.Since(start).Nanoseconds(),
		Turn: turn, LocalTurn: local})
	return &p.Simulation[len(p.Simulation)-1]
}

func (p *frameProfile) plotSoundRequestEnd(start time.Time) {
	if p == nil || start.IsZero() || !p.active.Load() {
		return
	}
	p.PlotSoundRequests = append(p.PlotSoundRequests, plotSoundRequestSample{
		StartNS: start.Sub(p.start).Nanoseconds(), WallNS: time.Since(start).Nanoseconds(),
	})
}

func (p *frameProfile) recordUnitPublication(sample *simulationSample, value *presentation.UnitFramePublication) {
	if p == nil || sample == nil || (!p.UnitPalettes && !p.UnitVisibility) || value == nil {
		return
	}
	observation := &profileUnitPublication{Incarnation: value.Frame.Incarnation,
		Ordinal: value.Frame.Ordinal, Delta: value.Frame.Delta,
		RenderInterfaceOnly: value.Frame.RenderInterfaceOnly, CaptureWorld: value.Frame.CaptureWorld,
		Views: len(value.Views), Draws: len(value.Draws), PartialMessages: len(value.Partial),
		Bodies:                  make([]profileUnitBody, 0, len(value.Bodies)),
		OrdinaryEffectsComplete: value.OrdinaryEffects.Complete,
		GeneratedRoots:          append([]presentation.GeneratedModelRootIdentity(nil), value.OrdinaryEffects.GeneratedRoots...)}
	if len(value.Partial) != 0 {
		observation.FirstPartial = value.Partial[0]
	}
	for _, body := range value.Bodies {
		if body == nil {
			continue
		}
		copy := profileUnitBody{Serial: body.Serial, Generation: body.Generation,
			Frame: body.Frame, Issue: body.Issue, Members: make([]profileUnitMember, 0, len(body.Members))}
		for _, member := range body.Members {
			row := profileUnitMember{Ordinal: member.Ordinal, Flags: member.Flags, Path: member.Path,
				Time: member.Time, PoseTime: member.PoseTime, Visible: member.Visible, Cold: member.Cold,
				Views: len(member.Views), Issue: member.Issue}
			for _, view := range member.Views {
				generatedPacket := view.Generated != nil && view.Generated.Packet != nil
				if view.Packet != nil || generatedPacket {
					row.PacketViews++
				}
				if view.Packet != nil {
					row.PacketRows += view.Packet.Len()
				}
				if generatedPacket && view.Generated.Packet.Observation() != nil {
					row.PacketRows++
				}
				if view.Tree != nil {
					row.LegacyViews++
				}
			}
			for _, draw := range value.Draws {
				if draw.Parent == nil && draw.Effect == nil && draw.Flag == nil &&
					draw.Serial == body.Serial && draw.Generation == body.Generation && draw.Member.Ordinal == member.Ordinal {
					row.Draws++
				}
			}
			copy.Members = append(copy.Members, row)
		}
		observation.Bodies = append(observation.Bodies, copy)
	}
	for segmentIndex, draw := range value.Draws {
		if effect := draw.Effect; effect != nil {
			row := profileEffectDrawView{
				Segment: segmentIndex, SourceKey: draw.SourceKey, ViewIndex: draw.ViewIndex,
				Serial: draw.Serial, Generation: draw.Generation, GeneratedRoot: effect.GeneratedRoot,
				RenderClass: effect.RenderClass, EffectSourceKey: effect.SourceKey, DrawFlag: effect.DrawFlag,
				ModelWorld: effect.ModelWorld, RootView: effect.RootView(),
				Packet: effect.Packet != nil, Legacy: effect.View.Tree != nil,
			}
			if packet := effect.Packet; packet != nil {
				row.PacketRows = packet.Len()
				if err := packet.TailError(); err != nil {
					row.PacketTailError = err.Error()
				}
				failed, known := packet.FailedOccurrence()
				row.FailedOccurrenceKnown = known

				row.FailedOccurrence = nap.CurrentDrawObject{
					View: failed.View, Object: failed.Object, Source: failed.Source,
					Particle: failed.Particle, LegacyParticle: failed.LegacyParticle,
				}
			}
			observation.EffectDrawViews = append(observation.EffectDrawViews, row)
		}
		if flag := draw.Flag; flag != nil {
			row := profileFlagDrawView{
				Segment: segmentIndex, SourceKey: draw.SourceKey, ViewIndex: draw.ViewIndex,
				Serial: draw.Serial, FlagSerial: flag.State.Serial, UnitRevision: flag.State.UnitRevision,
				Packet: flag.Packet != nil, Legacy: flag.State.Current != nil,
			}
			if packet := flag.Packet; packet != nil {
				row.PacketRows = packet.Len()
				if err := packet.TailError(); err != nil {
					row.PacketTailError = err.Error()
				}
				row.FailedOccurrence, row.FailedOccurrenceKnown = packet.FailedOccurrence()
			}
			observation.FlagDrawViews = append(observation.FlagDrawViews, row)
		}
		if parent := draw.Parent; parent != nil {
			row := profileParentDrawView{
				Segment: segmentIndex, SourceKey: draw.SourceKey, ViewIndex: draw.ViewIndex,
				Serial: draw.Serial, Generation: draw.Generation, Role: parent.Role,
				RenderClass: parent.RenderClass, Root: parent.Root,
				Packet: parent.Packet != nil, Legacy: parent.Tree != nil, PacketGeometry: -1,
				LegacyGeometryCount: len(parent.Geometry), LegacyViewCount: len(parent.Views),
			}
			if packet := parent.Packet; packet != nil {
				row.PacketGeometry = packet.Geometry()
				if frozen := packet.Observation(); frozen != nil {
					row.PacketRows = 1

					if _, err := frozen.Draw(); err != nil {
						row.PacketDrawError = err.Error()
					}
				} else {
					row.PacketEmpty = true
				}
			}
			observation.ParentDrawViews = append(observation.ParentDrawViews, row)
		}
		if draw.Parent != nil || draw.Effect != nil || draw.Flag != nil {
			continue
		}
		for viewIndex, view := range draw.Member.Views {
			generatedPacket := view.Generated != nil && view.Generated.Packet != nil
			row := profileUnitDrawView{
				Segment: segmentIndex, SourceKey: draw.SourceKey, ViewIndex: draw.ViewIndex,
				Serial: draw.Serial, Generation: draw.Generation, MemberOrdinal: draw.Member.Ordinal,
				ViewOrdinal: viewIndex, View: view.View, Source: view.Source, AssetRef: view.AssetRef,
				Shadow: view.Shadow, Packet: view.Packet != nil || generatedPacket,
				Legacy: view.Tree != nil,
			}
			if view.Packet != nil {
				row.PacketRows = view.Packet.Len()
				for packetIndex := range row.PacketRows {
					_, _, namedSkin := view.Packet.OrderedRow(packetIndex)
					if namedSkin != nil {
						row.PacketNamedSkinRows++
					}
				}
			}

			if generatedPacket && view.Generated.Packet.Observation() != nil {
				row.PacketRows++
			}
			observation.DrawViews = append(observation.DrawViews, row)
		}
	}
	sample.UnitPublication = observation
}
func (p *frameProfile) input(kind string, posted time.Time) *profileEvent {
	if p == nil || posted.IsZero() || !p.active.Load() || posted.Before(p.start) {
		return nil
	}
	at := time.Now()
	p.Input = append(p.Input, profileEvent{Kind: kind, AtNS: at.Sub(p.start).Nanoseconds(), WaitNS: at.Sub(posted).Nanoseconds()})
	return &p.Input[len(p.Input)-1]
}

func (p *frameProfile) observeUnitDrawReady(row *frameSample, incarnation uint32) bool {
	if p.UnitDrawReady != nil {
		return false
	}
	if incarnation != p.readyUnitIncarnation {
		p.readyUnitIncarnation, p.readyUnitOrdinal, p.readyUnitObservations = incarnation, 0, 0
	}
	work := &row.Backend.UnitDraw
	attempt := work.LastAttempt
	if work.ResidentColdQueued != 0 || work.ResidentPending != 0 || work.ResidentCompleted != 0 || work.NativeSubmit.Errors != 0 ||
		attempt != nil && (!attempt.Applied || !attempt.Complete || attempt.Incarnation != incarnation) {
		p.readyUnitObservations = 0
		return false
	}
	if attempt == nil || incarnation == 0 || attempt.Ordinal <= p.readyUnitOrdinal ||
		attempt.Segments == 0 || attempt.Shapes == 0 || attempt.Triangles == 0 || work.NativeSubmit.Calls == 0 ||
		len(p.Frames) < 2 || row.Backend.Drawn <= p.Frames[len(p.Frames)-2].Backend.Drawn {
		return false
	}
	p.readyUnitOrdinal = attempt.Ordinal
	p.readyUnitObservations++
	if p.readyUnitObservations != 3 {
		return false
	}
	p.UnitDrawReady = &unitDrawReadyReceipt{
		Sample: len(p.Frames), AtNS: time.Since(p.start).Nanoseconds(),
		Incarnation: incarnation, Ordinal: attempt.Ordinal, Drawn: row.Backend.Drawn,
	}
	return true
}

func (p *frameProfile) recordUnitDraw(work window.UnitDrawWork) {

	if p == nil || !p.stop.IsZero() || work.LastAttempt == nil {
		return
	}
	p.LastUnitDraw = work
	attempt := work.LastAttempt
	if attempt.Complete {
		p.LastCompleteUnitFrame = attempt
	}
	if p.FirstUnitFailure == nil && (attempt.Stopped || attempt.PartialMessages != 0) {
		p.FirstUnitFailure = attempt
	}
}

func (p *frameProfile) recordUnitGeometryBodies(publication *presentation.UnitFramePublication, units []session.VisibleUnit, attempt *window.UnitDrawAttempt) {
	if p == nil || !p.UnitPalettes || !p.stop.IsZero() || publication == nil || attempt == nil || !attempt.Applied || !attempt.Complete ||
		attempt.Incarnation != publication.Frame.Incarnation || attempt.Ordinal != publication.Frame.Ordinal {
		return
	}
	for _, body := range publication.Bodies {
		if body == nil || body.Incarnation != attempt.Incarnation || body.Frame != attempt.Ordinal {
			continue
		}
		captured := false
		for _, geometry := range attempt.Geometry {
			if geometry.Draw.Serial == body.Serial && geometry.Draw.Generation == body.Generation {
				captured = true
				break
			}
		}
		if !captured {
			continue
		}
		known := false
		for _, prior := range p.UnitGeometryBodies {
			if prior.Incarnation == body.Incarnation && prior.Serial == body.Serial && prior.Generation == body.Generation {
				known = true
				break
			}
		}
		if known {
			continue
		}
		var match *session.VisibleUnit
		matches := 0
		for index := range units {
			unit := &units[index]
			if unit.Body != nil && unit.Body.Serial == body.Serial && unit.Body.Unit == unit.Unit {
				match = unit
				matches++
			}
		}
		if matches != 1 || match.Type == "" {
			continue
		}
		identity := profileUnitGeometryBody{
			Unit: match.Unit, Type: match.Type, Incarnation: body.Incarnation,
			Serial: body.Serial, Generation: body.Generation, Frame: body.Frame,
		}
		for _, member := range body.Members {
			identity.Members = append(identity.Members, profileUnitGeometryMember{
				Ordinal: member.Ordinal, MeshGroup: member.MeshGroup, Visible: member.Visible, Cold: member.Cold,
			})
		}
		p.UnitGeometryBodies = append(p.UnitGeometryBodies, identity)
	}
}

func (p *frameProfile) finish() {
	if p != nil && p.active.Swap(false) {
		p.stop = time.Now()
		p.ElapsedNS = p.stop.Sub(p.start).Nanoseconds()
		p.After = readRuntimeCounters()
	}
}
func (p *frameProfile) save() error {
	if p == nil {
		return nil
	}
	p.finish()

	for len(p.Input) > 0 && p.Input[len(p.Input)-1].AtNS > p.ElapsedNS {
		p.Input = p.Input[:len(p.Input)-1]
	}
	for len(p.Simulation) > 0 {
		last := p.Simulation[len(p.Simulation)-1]
		if last.StartNS+last.WallNS <= p.ElapsedNS {
			break
		}
		p.Simulation = p.Simulation[:len(p.Simulation)-1]
	}
	return errors.Join(json.NewEncoder(p.file).Encode(p), p.file.Close())
}

type slowDrawInterval struct {
	From, To          uint64
	EndNS, IntervalNS int64
	Kind              string
}

func (p *frameProfile) observeDraw(completed uint64, end int64, kind string) {
	if completed == p.lastDraw {
		return
	}
	if p.lastDraw != 0 && completed > p.lastDraw && end-p.lastDrawNS > int64(time.Second/60) {
		p.SlowDraws = append(p.SlowDraws, slowDrawInterval{From: p.lastDraw, To: completed, EndNS: end, IntervalNS: end - p.lastDrawNS, Kind: kind})
	}
	p.lastDraw, p.lastDrawNS = completed, end
}
