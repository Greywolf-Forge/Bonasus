package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

type Mode = presentation.Mode
type Bounds = presentation.Bounds
type Output struct {
	Name            string
	Bounds          Bounds
	WorkArea        Bounds
	Modes           []Mode
	Cloned, Primary bool
}

func (o Output) UsableBounds() Bounds {
	if o.WorkArea.Width > 0 && o.WorkArea.Height > 0 {
		return o.WorkArea
	}
	return o.Bounds
}

type SampleCounts = presentation.SampleCounts
type Display = presentation.Display

func SelectDisplay(client Bounds, outputs []Output) (Display, error) {
	selected := -1
	var area int64
	tied := false
	for i, o := range outputs {
		w := min(client.X+client.Width, o.Bounds.X+o.Bounds.Width) - max(client.X, o.Bounds.X)
		h := min(client.Y+client.Height, o.Bounds.Y+o.Bounds.Height) - max(client.Y, o.Bounds.Y)
		if w <= 0 || h <= 0 {
			continue
		}
		overlap := int64(w) * int64(h)
		if overlap > area {
			selected, area, tied = i, overlap, false
		} else if overlap == area {
			tied = true
		}
	}
	if selected < 0 || tied || outputs[selected].Cloned {
		return Display{}, errors.New("window has no unique active display output")
	}
	o := outputs[selected]

	if !o.Primary && len(outputs) != 1 {
		return Display{}, errors.New("selected output is not the primary display adapter")
	}
	v := Display{Client: client, Output: o.Name, Modes: eligibleModes(o.Modes)}
	if len(v.Modes) == 0 {
		return Display{}, errors.New("output offers no BTS resolution modes")
	}
	return v, nil
}
func eligibleModes(modes []Mode) []Mode {
	var result []Mode
	seen := map[Mode]bool{}
	for _, mode := range modes {
		if !seen[mode] && mode.Width >= 1024 && mode.Height >= 720 {
			seen[mode] = true
			result = append(result, mode)
		}
	}
	return result
}

type BinkReport struct {
	Asset                string
	Frames, SourceFrames int64
	Width, Height        int
	LastPTSNS            int64
	EOF                  bool
}

type MovieReport struct {
	Asset, SHA256                string
	Shapes, Triangles, Particles int
	Camera, Rig                  int32
	Time                         float32
}
type FlagReport struct {
	Unavailable         []string `json:",omitempty"`
	Visible             bool
	Player, Era         int32
	KFM, NIF, KF, Decal string
	Shapes, Triangles   int
	Time                float32
}
type PortraitReport struct {
	Visible                   bool
	TypeOnly                  bool
	Owner, ID, UnitType, Mode int32
	NIF, KFM, KF, Light       string
	Shapes, Triangles         int
	Time                      float32
}

type SceneReport struct {
	MultiLists            []MultiListReport  `json:",omitempty"`
	StaticEdits           []StaticEditReport `json:",omitempty"`
	DeferredWidgets       int                `json:",omitempty"`
	Plots                 []PlotReport       `json:",omitempty"`
	Help                  []string           `json:",omitempty"`
	Models                []ModelReport      `json:",omitempty"`
	Portraits             []PortraitReport   `json:",omitempty"`
	Flags                 []FlagReport       `json:",omitempty"`
	Bink                  []BinkReport       `json:",omitempty"`
	Movies                []MovieReport      `json:",omitempty"`
	Forms                 []gfc.PopupForm    `json:",omitempty"`
	RetainedButtonSkins   int                `json:",omitempty"`
	RetainedTableCaptions int                `json:",omitempty"`
	RetainedPanels        int                `json:",omitempty"`
	RetainedPortraitViews int                `json:",omitempty"`
	RetainedActors        int                `json:",omitempty"`
	RootUpdates           uint64             `json:",omitempty"`
	LabelReorders         uint64             `json:",omitempty"`
	PaintUpdates          uint64             `json:",omitempty"`
	Revision              uint64
	Dialogs, Widgets      int
	Screens               []string `json:",omitempty"`
	PendingGraphics       []string `json:",omitempty"`
	Tabs                  []string
	Selected              []int
	Textures              []SceneTexture `json:",omitempty"`
}

type SceneTexture struct {
	ErrorTexture                       bool   `json:",omitempty"`
	UnsetSampler                       bool   `json:",omitempty"`
	MipCount                           uint32 `json:",omitempty"`
	SourceFaces                        uint32 `json:",omitempty"`
	Path, Layer, Archive, SourceSHA256 string
	Width, Height                      uint32
	Region                             []uint32 `json:",omitempty"`
}

type SpaceShipReport struct {
	Project, Part, Art, UpAxis                  int32
	FileRow, ComponentRow, Root, Camera, Target int
	Eye, Aim                                    nap.NIFVec3
	VerticalFOV, Near, Far                      float32
	Geometry                                    []uint32
	Passes                                      int
}

type ModelReport struct {
	SpaceShip                               *SpaceShipReport `json:",omitempty"`
	Widget, NIF, Environment                string
	Visible                                 bool
	Angle                                   float32
	Shapes, Triangles, EnvironmentTriangles int
	Sources                                 []string
}

type StaticScrollReport struct {
	Geometry                                    gfc.ScrollGeometry
	Range                                       gfc.ScrollRange
	Bar, Middle, Grip                           [4]float32
	ShaftState                                  [3]string
	GripState                                   string
	Captured, Dragging, PageForward, PageActive bool
	Original, Tracking                          [2]int32
}

type StaticEditReport struct {
	Caption                       string
	Widget                        string
	Owner, Allocation             uint64
	Bounds                        [4]float32
	Full, Client, Content, Offset [2]int32
	Scroll                        [2]StaticScrollReport
	Bars                          gfc.StaticEditPresence
	Pending                       bool
}

type MultiListReport struct {
	Widget            string
	Owner, Allocation uint64
	Bounds            [4]float32
	Columns, Lists    int32
	Scroll            [2]int
	Cells             []gfc.CellPlacement
}
