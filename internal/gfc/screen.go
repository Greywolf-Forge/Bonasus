package gfc

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/minimap"
)

type Rect struct{ X, Y, Width, Height int32 }
type WidgetAction struct{ Type, Data1, Data2 int32 }

type StyleLookup func(string) (*theme.Style, error)

func (o *Owner) BindWidgetHelpSource(source func() (HelpSource, bool, error)) {
	o.widgetHelpSource = source
}

func (o *Owner) localWidgetHelp() (HelpSource, error) {
	var none HelpSource
	if o.widgetHelpSource == nil {
		return none, nil
	}
	src, local, err := o.widgetHelpSource()
	id := src.Local
	if err != nil || id[0] == 0 {
		return none, err
	}

	if f := o.Snapshot(); f != nil {
		if d := f.dialogs[id[0]]; d != nil && d.Native != nil && (d.Modal || d.TakesFocus) && d.enabled() && id[1] == 1 {

			for i := range d.Nodes {
				n := &d.Nodes[i]
				if n.inputGeneration == id[2] && n.WidgetAction != nil && !n.NoMouseHit {
					return src, nil
				}
			}
			return none, nil
		}
		if q, ok := f.forms[id[0]]; ok {
			if q.SDKBuilt && !q.Minimized && q.Serial == id[1] && id[2] > 0 && id[2] <= uint64(len(q.Buttons)) && q.Buttons[id[2]-1].UsesSDKHelp() && !f.formCovered(id[0]) {
				return src, nil
			}
			return none, nil
		}
	}
	s, _ := o.findScreen(id[0])
	if s == nil || !s.Active || s.RootHidden || s.activation != id[1] {
		return none, nil
	}

	if !local {
		if s.mainSlot {
			if !s.Help.Floating {
				return none, nil
			}
		} else if s.PassInput || !o.NonpassingScreen() {
			return none, nil
		}
	}
	for i := range s.Widgets {
		w := &s.Widgets[i]
		if w.allocation != id[2] || !sameWidgetBranch(s, s, *w, *w, true) {
			continue
		}
		if src.hasCell {
			if birth, ok := w.helpCellBirth(src.cell); !ok || birth != src.birth {
				return none, nil
			}
		}
		return src, nil
	}
	return none, nil
}

func (o *Owner) BindStyles(lookup StyleLookup) { o.lookupStyle = lookup }

func (o *Owner) applyNamedStyle(target *theme.Style, name string) error {
	if o.lookupStyle == nil {
		return nil
	}
	style, err := o.lookupStyle(name)
	if err == nil && style != nil {
		*target = *style
	}
	return err
}

type ScreenWidget struct {
	NativeLeader *NativePlayerLeader `json:",omitempty"`
	WidgetHelp   WidgetHelpText      `json:",omitempty"`

	HelpLabel         bool
	pointAt           bool
	bitmapAt          bool
	ToolTip           string
	ToolTipStyle      theme.Style
	ToolTipAlignment  uint32
	ordinaryRootBand  bool
	Plot              *PlotGraphic
	Drawing           *Drawing
	Edit              *ScreenEdit
	PullDown          *PullDown
	Slider            *ScreenSlider
	Graph             *Graph
	List              *TextList
	SelectionDisabled bool
	Portrait          *UnitPortrait
	Model             *ModelGraphic
	ModelParams       [3]float32
	ModelBackground   bool
	Flag              *FlagAppearance
	allocation        uint64
	AutoPlaced        bool

	Unplaced                       bool
	ExitButton                     bool
	EndTurnButton, EndTurnText     bool
	EndState, HiddenEndState       string
	EndRevision, HiddenEndRevision uint64
	Bar                            *StackedBar
	Table                          *Table
	Multi                          *MultiList
	ScrollFormMargin               [4]int

	ImageSize                                           [2]int32
	HighlightArt                                        string
	Checked, Disabled                                   bool
	HitTest                                             int32
	ActivationFlags                                     uint8
	PanelRGB                                            [3]int32
	HasPanelRGB                                         bool
	ViewMin                                             [2]int32
	NamedStyle                                          theme.Style
	incarnation                                         uint64
	MovieBackground                                     string
	LeaderMotion                                        *PortraitMotion `json:",omitempty"`
	Kind, Name, Parent, Text, Help, Art                 string
	Group                                               string `json:",omitempty"`
	Rect                                                Rect
	Action                                              WidgetAction
	Style, Font, Justify, Subject, Attitude, ButtonSize int32
	Z                                                   float64
	Vertical, Scroll, Option, Hidden, AutoExpand        bool
	sdkPrivateScene                                     bool
}

func (w ScreenWidget) HasLabelHelp() bool {
	return w.Kind == "Label" && w.ordinaryRootBand && !w.HelpLabel
}

func (w ScreenWidget) HasBitmapAction() bool {
	return w.Kind == "Image" && w.bitmapAt
}

func (w ScreenWidget) PointCaptionBounds(origin Rect, width, height int) (Rect, error) {
	if width < 0 || height < 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return origin, errors.New("invalid point caption size")
	}
	x, y := int(origin.X), int(origin.Y)
	if !w.pointAt || w.Kind == "Label" {
		if w.Justify&4 != 0 {
			x -= width / 2
		} else if w.Justify&2 != 0 {
			x -= width
		}
	}
	if !w.pointAt && w.Justify&8 != 0 {
		y -= height / 2
	}
	if x < math.MinInt32 || y < math.MinInt32 {
		return origin, errors.New("point caption exceeds GFC coordinates")
	}
	return Rect{X: int32(x), Y: int32(y), Width: int32(width), Height: int32(height)}, nil
}

func (w ScreenWidget) Allocation() uint64 { return w.allocation }

func (w ScreenWidget) UsesSDKPrivateScene() bool { return w.sdkPrivateScene }

type HelpSource struct {
	Local   [3]uint64
	cell    CellAddress
	birth   uint64
	hasCell bool
}

func (w ScreenWidget) helpCellBirth(addr CellAddress) (uint64, bool) {
	switch {
	case w.Table != nil:
		pos := TablePosition{addr.Ordinal, addr.Row}
		item, ok := w.Table.Cells[pos]
		return item.birth, ok && w.Table.contains(pos) && item.Kind != TableControl
	case w.List != nil:
		if item, ok := w.List.at(addr.Ordinal); ok && addr.Row == 0 {
			return item.birth, true
		}
	case w.Multi != nil:
		if item, ok := w.Multi.item(addr); ok {
			return item.birth, true
		}
	}
	return 0, false
}

func (in Input) HelpSource() HelpSource {
	var src HelpSource
	src.Local[0], src.Local[1], src.Local[2] = in.HoverIdentity()
	if src.Local[0] != 0 && in.IsScreen() && in.Cell != nil {
		birth, ok := in.Frame.screens[in.Dialog].Widgets[in.Control].helpCellBirth(*in.Cell)
		if !ok {
			return HelpSource{}
		}
		src.cell, src.birth, src.hasCell = *in.Cell, birth, true
	}
	return src
}

type HelpArea struct {
	HelpSource
	Width, X, Y                   int32
	Configured, Floating, Visible bool
	Style                         theme.Style
	Text                          string
}

type capturedControl struct {
	name       string
	allocation uint64
}

type Screen struct {
	activity      *activityFeed
	privateModels *privateModelLifecycle

	Ship                                                  *SpaceShip
	spaceShipKnownNull                                    bool
	stagedTableItems                                      []string
	hideLists                                             map[int32][]capturedControl
	RootHidden                                            bool
	closeRequested                                        bool
	rootRevision                                          uint64
	Minimap                                               Minimap
	Help                                                  HelpArea
	Focus                                                 string
	mainInterface, mainSlot                               bool
	handle, serial, activation                            uint64
	movieAllocation                                       uint64
	movieFallback                                         uint64
	Name, SoundScript                                     string
	ID, PopupState, SoundID                               int32
	Rect                                                  Rect
	Active, PassInput, Background, ForcedRedraw           bool
	Persistent, InterfaceOnly, AlwaysShown, CloseOnEscape bool
	Group                                                 int32
	Widgets                                               []ScreenWidget
	named                                                 map[string]int
}

func (s Screen) Handle() uint64 { return s.handle }

func (s Screen) Activation() uint64 { return s.activation }

func (s *Screen) clone() *Screen {
	return s.copyScreen(false)
}

func (s *Screen) copyScreen(shareBars bool) *Screen {
	c := *s
	if s.Ship != nil {
		copy := *s.Ship
		c.Ship = &copy
	}
	c.activity = nil
	c.privateModels = nil
	c.Widgets = slices.Clone(s.Widgets)
	c.stagedTableItems = slices.Clone(s.stagedTableItems)
	for i := range c.Widgets {
		c.Widgets[i].detachEdit()
		if d := c.Widgets[i].Drawing; d != nil {
			copy := *d
			copy.owned = false
			c.Widgets[i].Drawing = &copy
		}
		if d := c.Widgets[i].PullDown; d != nil {
			detached := *d
			detached.Items = slices.Clone(d.Items)
			c.Widgets[i].PullDown = &detached
		}
		if sl := c.Widgets[i].Slider; sl != nil {
			detached := *sl
			c.Widgets[i].Slider = &detached
		}
		if g := c.Widgets[i].Graph; g != nil {
			c.Widgets[i].Graph = g.clone()
		}
		if p := c.Widgets[i].Plot; p != nil {
			detached := *p
			c.Widgets[i].Plot = &detached
		}
		if m := c.Widgets[i].Model; m != nil {
			detached := *m
			detached.Attachments = slices.Clone(m.Attachments)
			if m.Ship != nil {
				ship := *m.Ship
				detached.Ship = &ship
			}
			if m.Info != nil {
				info := *m.Info
				detached.Info = &info
			}
			if m.Building != nil {
				building := *m.Building
				detached.Building = &building
			}
			c.Widgets[i].Model = &detached
		}
		if flag := c.Widgets[i].Flag; flag != nil {
			copy := *flag
			c.Widgets[i].Flag = &copy
		}
		if b := c.Widgets[i].Bar; b != nil && !shareBars {
			c.Widgets[i].Bar = b.clone()
		}
		if t := c.Widgets[i].Table; t != nil {
			c.Widgets[i].Table = t.clone()
		}
		if l := c.Widgets[i].List; l != nil {
			c.Widgets[i].List = l.clone()
		}
		if m := c.Widgets[i].Multi; m != nil {
			c.Widgets[i].Multi = m.clone()
		}
	}
	c.hideLists = maps.Clone(s.hideLists)
	c.named = maps.Clone(s.named)
	return &c
}
func (f *Frame) Screens() []Screen { return f.screenCopies(false) }

func (f *Frame) ActiveScreens() []Screen { return f.screenCopies(true) }
func (f *Frame) SameOwner(other *Frame) bool {
	return f != nil && other != nil && f.source != nil && f.source == other.source
}
func (f *Frame) screenCopies(activeOnly bool) []Screen {
	if f == nil {
		return nil
	}
	keys := f.screenStack()
	out := make([]Screen, 0, len(keys))
	for _, key := range keys {
		if screen := f.screens[key]; !activeOnly || screen.Active {
			out = append(out, *screen.clone())
		}
	}
	return out
}
func (o *Owner) SetClientSize(width, height int32) error {
	if width <= 0 || height <= 0 {
		return errors.New("GFC viewport must have a positive size")
	}
	o.clientWidth, o.clientHeight = width, height
	return nil
}

var screenTypes = map[string]string{
	"attachDropDownBoxGFC": "ccb", "addDropDownBoxGFC": "ziiiiiii", "addPullDownString": "zziib", "getSelectedPullDownID": "z", "getPullDownType": "zi", "getPullDownData": "zi",
	"addSlider": "ziiiiiiiiiib", "attachSlider": "cciiiiiiiiiib",
	"modifyString": "zzu", "modifyLabel": "czu",
	"addGraphWidget": "zzzfffffiii", "addGraphLayer": "zii", "addGraphData": "zffi", "clearGraphData": "zi", "setGraphLabelX": "zz", "setGraphLabelY": "zz", "setGraphXDataRange": "zff", "setGraphYDataRange": "zff", "setGraphGrid": "cffff",
	"screen": "si", "setMainInterface": "b", "getXResolution": "", "getYResolution": "", "centerX": "i", "centerY": "i",
	"isActive": "", "getPythonFileID": "", "setShowFor": "i", "setDimensions": "iiii", "showScreen": "ib",
	"setRenderInterfaceOnly": "b", "getRenderInterfaceOnly": "", "setPersistent": "b", "isPersistent": "",
	"isAlwaysShown": "", "setAlwaysShown": "b", "setCloseOnEscape": "b", "setScreenGroup": "i",
	"deleteWidget": "z", "setDying": "b",
	"hideScreen": "", "hide": "s", "show": "s", "playMovie": "sfffff", "addReligionMovieWidgetGFC": "ssiiiiiii",
	"showWindowBackground": "b", "enableWorldSounds": "b", "setForcedRedraw": "b", "setSoundId": "i", "setSound": "s", "setStyle": "ss",
	"addStackedBarGFC": "siiiiiiii", "addStackedBarGFCAt": "ssiiiiiiii", "setStackedBarColors": "sii", "setStackedBarColorsAlpha": "siif", "setStackedBarColorsRGB": "siiiii", "setBarPercentage": "sif",
	"addListBoxGFC": "zziiiii", "attachListBoxGFC": "zzzi", "enableSelect": "zb", "clearListBoxGFC": "z", "updateListBox": "z",
	"setSelectedListBoxStringGFC": "zi", "appendListBoxString": "zziiii", "prependListBoxString": "zziiii", "appendListBoxStringNoUpdate": "zziiii", "setListBoxStringGFC": "ziziiii",
	"getScreenGroup": "", "isRequiredForcedRedraw": "", "getCurrentTime": "", "setLeaderheadAdvisor": "ci",
	"setLeaderheadMood": "ci", "performLeaderheadAction": "ci", "leaderheadKeyInput": "ci",
	"addTableHeaderGFC": "csiiii", "addSimpleTableControlGFC": "ciiiii", "addItemToTableGFC": "csiii", "commitTableRow": "c",
	"getCheckBoxState": "c", "getTableNumColumns": "c",
	"selectRow": "zib", "isRowSelected": "zi", "getTableText": "zuu", "updateAppropriateCitySelection": "zii",
	"attachTableControlGFC": "ccibbiii", "addTableControlGFC": "siiiiibbiii", "addTableControlGFCWithHelp": "siiiiibbiiis",
	"setTableColumnHeader": "sisi", "setTableColumnRightJustify": "si", "appendTableRow": "c", "getTableNumRows": "c", "setTableNumRows": "ci", "setTableRowHeight": "cii", "setTableTextKey": "cisisiiiii", "setTableText": "siisniiii", "setTableInt": "siisniiii", "setTableDate": "siisniiii", "enableSort": "s", "enableGridlines": "cbb", "attachControlToTableCell": "ssii",
	"addMultiListControlGFCAt": "ccsiiiiiiii", "addMultiListControlGFC": "ssiiiiiiii", "attachMultiListControlGFC": "sssiiii", "clearMultiList": "s", "selectMultiList": "si", "appendMultiListButton": "ssiiiib", "disableMultiListButton": "siis", "enableMultiListPulse": "sbii",
	"addCheckBoxGFC": "sssiiiiiiii", "addCheckBoxGFCAt": "ssssiiiiiiiib",
	"setState": "sb", "enable": "sb", "setHitTest": "si", "changeImageButton": "ss", "changeDDSGFC": "ss",
	"updateMinimapColorFromMap": "if", "setMinimapColor": "iiiif", "minimapFlashPlot": "iiif", "minimapClearAllFlashingTiles": "", "updateMinimap": "f",
	"bringMinimapToFront": "", "setMinimapMap": "iiidiiiif", "initMinimap": "fffff", "setMinimapMode": "i", "setMinimapNoRender": "b",
	"setMinimapSectionOverride": "ffff", "updateMinimapVisibility": "", "updateMinimapSection": "bb",
	"setHelpTextArea": "fifffbsbbii", "setHelpTextString": "s", "setExitText": "suppfi", "addEditBoxGFC": "ciiiiiiii", "getEditBoxString": "c", "setEditBoxString": "cs", "setEditBoxMaxCharCount": "cii",
	"changeDrawControl": "cc", "addDrawControlAt": "ccciiiiiii", "addDrawControl": "sniiiiiii", "addLineGFC": "ssiiiii", "removeLineGFC": "ss",
	"setEndTurnState": "ss", "showEndTurn": "s", "hideEndTurn": "s", "moveItem": "sfff", "setPanelSize": "siiii",
	"registerHideList": "rii", "hideList": "i",
	"addSpecificUnitGraphicGFC": "siiiiiiiiifffb",
	"addModelGraphicGFC":        "ssiiiiiiifff",
	"addToModelGraphicGFC":      "ss", "changeModelGraphicTextureGFC": "ss", "setModelGraphicRotationRateGFC": "sf",
	"addUnitGraphicGFC": "siiiiiiiifffb", "addBuildingGraphicGFC": "siiiiiiiifffb",
	"addBonusGraphicGFC": "siiiiiiiifffb", "addImprovementGraphicGFC": "siiiiiiiifffb",
	"addPlotGraphicGFC":     "siiiiPibiii",
	"addSpaceShipWidgetGFC": "siiiiiiiii",
	"setSpaceShip":          "i", "spaceShipCanChangeType": "i", "spaceShipChangeType": "i", "spaceShipZoom": "i",
	"spaceShipFinalize": "", "spaceShipLaunch": "",
	"addFlagWidgetGFC": "siiiiiiii",
	"setImageButton":   "ssiiiiiii", "setImageButtonAt": "sssiiiiiii",
	"setActivation": "si", "setPanelColor": "siii", "setViewMin": "sii", "setFocus": "s",
	"moveToFront": "s", "moveToBack": "s", "moveForward": "c", "moveBackward": "c", "addScrollPanel": "ssiiiii", "attachPanel": "ssssbbi", "attachPanelAt": "ssssbbiiiiiiii", "addDDSGFCAt": "sssiiiiiiib",
	"addPanel": "sssbbiiiii", "addLeaderheadGFC": "siiiiiiiii", "addDDSGFC": "ssiiiiiii",
	"addMultilineText": "ssiiiiiiii", "attachLabel": "sss", "attachSeparator": "ssbi", "attachImageButton": "sssiiiib",
	"attachButtonGFC": "ccsiii", "attachTextGFC": "sssiiii", "attachCheckBoxGFC": "ssssiiiiii",
	"attachMultilineText": "sssiiii",
	"setText":             "sssippfiiii", "setTextAt": "sssippfiiii", "setLabelAt": "sssjppfiiii",
	"setHelpLabel": "cczjppfiz", "setToolTipAlignment": "ci", "setLabel": "sssjppfiiii", "setButtonGFC": "sssiiiiiiii",
}

func ScreenMethods() []string {
	m := slices.Collect(maps.Keys(screenTypes))
	slices.Sort(m)
	return m
}

func (o *Owner) findScreen(k uint64) (*Screen, bool) {
	if s, touched := o.screenChanges[k]; touched {
		return s, true
	}
	if f := o.view.Load(); f != nil && f.screens[k] != nil {
		return f.screens[k], false
	}
	return nil, false
}

func (o *Owner) BindScreenRegistration(notify func(int32) error) {
	o.beforeScreenRegistration = notify
}

func (o *Owner) BindScreenDying(notify func() error) {
	o.beforeScreenDying = notify
}

func (o *Owner) borrowScreen(name string, id int32) (int64, error) {

	for _, handle := range o.screenOrder {
		if s, _ := o.findScreen(handle); s != nil && s.ID == id {
			return int64(handle), nil
		}
	}
	if s := o.mainScreen(); s != nil && s.ID == id {
		return int64(s.handle), nil
	}
	if o.next >= math.MaxInt64 {
		return 0, errors.New("GFC identity exhausted")
	}
	o.next++
	handle := o.next
	s := &Screen{handle: handle, Name: name, ID: id, SoundID: -1, CloseOnEscape: true,
		named: make(map[string]int), spaceShipKnownNull: true, activity: o.activity, privateModels: o.privateModels}

	if err := o.activity.append(ActivityOp{Kind: ActivityRootCreate, Node: s.activityRoot()}); err != nil {
		return 0, err
	}
	if o.beforeScreenRegistration != nil {
		if err := o.beforeScreenRegistration(id); err != nil {
			return 0, o.activity.reject(err)
		}
	}

	if err := o.activity.failure(); err != nil {
		return 0, err
	}
	if !o.active {
		return 0, errors.New("GFC Screen constructor lost its transaction")
	}
	if o.screenChanges == nil {
		o.screenChanges = make(map[uint64]*Screen)
	}
	o.screenOrder = append(o.screenOrder, handle)
	o.screenChanges[handle] = s
	o.hierarchyDirty = true
	return int64(handle), nil
}
func (o *Owner) writableScreen(handle uint64, s *Screen, staged bool) *Screen {
	if !staged {
		if o.screenChanges == nil {
			o.screenChanges = make(map[uint64]*Screen)
		}
		s = s.copyScreen(true)
		o.screenChanges[handle] = s
	}
	s.activity = o.activity
	s.privateModels = o.privateModels
	return s
}

func (s *Screen) setHidden(idx int, hidden bool) bool {
	w := &s.Widgets[idx]
	if err := s.activity.append(ActivityOp{Kind: ActivityShowWrite, Target: s.activityRef(*w), Value: !hidden}); err != nil {
		return false
	}
	if w.Hidden == hidden {
		return false
	}
	s.serial++
	w.incarnation = s.serial
	w.Hidden = hidden
	return true
}

func (s *Screen) put(w ScreenWidget) error {
	for parent := w.Parent; parent != "" && parent != "Background"; {
		if parent == w.Name {
			return fmt.Errorf("cyclic GFC parent %q", parent)
		}
		idx, ok := s.named[parent]
		if !ok {
			return fmt.Errorf("GFC parent %q has no widget", parent)
		}
		parent = s.Widgets[idx].Parent
	}
	if w.Kind != "BinkMovie" && w.Kind != "ModelMovie" && (w.Rect.Width < 0 || w.Rect.Height < 0) {
		return fmt.Errorf("negative GFC extent for %q", w.Name)
	}
	records := uint64(1)
	if _, replacing := s.named[w.Name]; w.Name != "" && replacing {
		records++
	}
	if err := s.activity.admit(records); err != nil {
		return err
	}
	s.serial++
	w.incarnation = s.serial
	w.allocation = s.serial

	if w.Kind == "Leaderhead" || w.Kind == "ModelMovie" {
		if err := s.privateModelCreate(&w); err != nil {
			return err
		}
	}
	if w.Name != "" {
		if i, ok := s.named[w.Name]; ok {

			s.removeBranch(i)
			if s.privateModels != nil && s.privateModels.failure != nil {
				return s.privateModels.failure
			}
			if err := s.activity.failure(); err != nil {
				return err
			}
		}
	}
	if w.Kind != "Leaderhead" && w.Kind != "ModelMovie" {
		if err := s.privateModelCreate(&w); err != nil {
			return err
		}
	}
	if err := s.activity.append(ActivityOp{Kind: ActivityAttach, Node: s.activityDescriptor(w)}); err != nil {
		return err
	}
	if w.Name != "" {
		s.named[w.Name] = len(s.Widgets)
	}
	s.Widgets = append(s.Widgets, w)
	return s.privateModelAttach(w)
}

func (o *Owner) ScreenCall(handle uint64, method string, a []any) (int64, error) {
	return o.screenCall(handle, method, a, nil, nil)
}

func (o *Owner) AddReligionMovie(handle uint64, args []any, hide func(uint64) error) (int64, error) {
	return o.screenCall(handle, "addReligionMovieWidgetGFC", args, nil, hide)
}

func (o *Owner) ShowScreen(handle uint64, args []any, hide func(uint64) error) (string, error) {
	if hide == nil {
		return "", errors.New("missing screen close receiver")
	}
	var sound string
	_, err := o.screenCall(handle, "showScreen", args, &sound, hide)
	return sound, err
}

func (o *Owner) screenCall(handle uint64, method string, a []any, text *string, hide func(uint64) error) (result int64, err error) {
	if o.privateModels != nil && o.privateModels.failure != nil {
		return 0, o.privateModels.failure
	}
	if failure := o.activity.failure(); failure != nil {
		return 0, failure
	}
	defer func() {
		if o.privateModels != nil && o.privateModels.failure != nil && !errors.Is(err, o.privateModels.failure) {
			err = errors.Join(err, o.privateModels.failure)
		}
		if failure := o.activity.failure(); failure != nil && !errors.Is(err, failure) {
			err = errors.Join(err, failure)
		}
	}()
	if !o.active {
		return 0, errors.New("GFC screen call outside a script transaction")
	}
	sig, ok := screenTypes[method]
	if !ok || len(sig) != len(a) {
		return 0, fmt.Errorf("invalid CyGInterfaceScreen.%s arity", method)
	}
	for i, k := range sig {
		var valid bool
		switch k {
		case 'P':
			v, ok := a[i].(PlotPoint)
			valid = ok && v.X >= 0 && v.Y >= 0
			for _, f := range v.Point {
				valid = valid && !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0)
			}
		case 'd':
			_, valid = a[i].([]byte)
		case 'r':
			rows, ok := a[i].([]string)
			valid = ok
			for _, v := range rows {
				if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
					valid = false
					break
				}
			}
		case 'c':

			var key string
			switch v := a[i].(type) {
			case nil:
				valid = true
			case string:
				key, valid = v, true
			case []byte:
				key, valid = string(v), true
			}
			a[i], _, _ = strings.Cut(key, "\x00")
		case 'z':
			v, ok := a[i].(string)
			if ok {
				v, _, _ = strings.Cut(v, "\x00")
				a[i] = v
			}
			valid = ok && utf8.ValidString(v)
		case 'n':

			if a[i] == nil {
				a[i] = ""
			}
			fallthrough
		case 's':
			v, ok := a[i].(string)
			valid = ok && utf8.ValidString(v) && !strings.ContainsRune(v, 0)
		case 'i', 'j':

			switch v := a[i].(type) {
			case int32:
				valid = true
			case uint32:

				if k == 'j' {
					a[i], valid = int32(v), true
				}
			case bool:
				var n int32
				if v {
					n = 1
				}
				a[i], valid = n, true
			}
		case 'u':
			switch v := a[i].(type) {
			case uint32:
				valid = true
			case int32:
				valid = v >= 0
			case bool:
				valid = true
			}
		case 'p':

			var point float32
			switch v := a[i].(type) {
			case int32:
				point, valid = float32(v), true
			case float64:
				point, valid = float32(v), true
			}
			if valid {

				pixel := int32(math.MinInt32)
				if point >= math.MinInt32 && point < 1<<31 {
					pixel = int32(point)
				}
				a[i] = pixel
			}
		case 'f':
			v, ok := a[i].(float64)
			valid = ok && !math.IsNaN(v) && !math.IsInf(v, 0)
			if n, ok := a[i].(int32); ok {
				a[i] = float64(n)
				valid = true
			}
		case 'b':
			_, valid = a[i].(bool)
			if n, ok := a[i].(int32); ok {
				a[i] = n != 0
				valid = true
			}
		}
		if !valid {
			return 0, fmt.Errorf("CyGInterfaceScreen.%s argument %d has type %T", method, i+1, a[i])
		}
	}
	i := func(n int) int32 { return a[n].(int32) }
	str := func(n int) string { return a[n].(string) }
	b := func(n int) bool { return a[n].(bool) }
	rect := func(n int) Rect { return Rect{i(n), i(n + 1), i(n + 2), i(n + 3)} }
	action := func(n int) WidgetAction { return WidgetAction{i(n), i(n + 1), i(n + 2)} }
	if method == "screen" {
		return o.borrowScreen(str(0), i(1))
	}
	s, staged := o.findScreen(handle)
	if s == nil {
		return 0, errors.New("GFC screen handle has expired")
	}
	if method == "addReligionMovieWidgetGFC" && o.privateModels != nil {
		if o.privateModels.NoMovies == nil {
			return 0, errors.New("Movie factory has no actual NoMovies option receiver")
		}
		disabled, queryErr := o.privateModels.NoMovies()
		if queryErr != nil {
			return 0, queryErr
		}
		if disabled {
			if hide == nil {
				return 0, errors.New("Movie NoMovies branch has no full screen close receiver")
			}

			return 0, hide(handle)
		}
	}
	switch method {
	case "setSpaceShip", "spaceShipZoom", "spaceShipChangeType", "spaceShipCanChangeType":
		return o.shipCall(s, staged, method, i(0))
	case "spaceShipFinalize", "spaceShipLaunch":
		return o.shipCall(s, staged, method, -1)
	case "setShowFor":
		return 0, o.showTimers.set(handle, i(0))
	case "updateMinimapColorFromMap", "setMinimapColor", "minimapFlashPlot", "minimapClearAllFlashingTiles", "updateMinimap":
		return 0, o.changeMinimap(s, method, a)
	case "bringMinimapToFront":

		pos, move, err := s.archiveFront()
		if err != nil || !move {
			return 0, err
		}
		s = o.writableScreen(handle, s, staged)
		if s.moveBranch(pos, true) {
			o.rootCandidate = handle
			o.hierarchyDirty = true
		}
		return 0, s.activity.failure()
	case "isAlwaysShown":
		if s.AlwaysShown {
			return 1, nil
		}
		return 0, nil
	case "isActive", "isPersistent", "getRenderInterfaceOnly":
		if method == "isActive" && s.Active || method == "isPersistent" && s.Persistent || method == "getRenderInterfaceOnly" && s.InterfaceOnly {
			return 1, nil
		}
		return 0, nil
	case "getSelectedPullDownID", "getPullDownType", "getPullDownData":
		return s.pullDown(str(0)).lookup(method, a), nil
	case "getCheckBoxState":
		if pos, ok := s.named[str(0)]; ok && str(0) != "" {
			w := &s.Widgets[pos]
			if w.Kind == "ArtCheck" && w.Checked {
				return 1, nil
			}
		}
		return 0, nil
	case "getTableNumColumns":
		if t := s.table(str(0)); t != nil && str(0) != "" {
			return int64(t.Columns), nil
		}
		return 0, nil
	case "getEditBoxString":
		if text == nil {
			return 0, errors.New("getEditBoxString requires a text receiver")
		}
		*text = ""
		if index, ok := s.named[str(0)]; ok && s.Widgets[index].Edit != nil {
			*text = s.Widgets[index].Text
		}
		return 0, nil
	case "getTableText":
		if text == nil {
			return 0, errors.New("getTableText requires a text receiver")
		}
		*text = s.table(str(0)).plain(tableIndex(a[1]), tableIndex(a[2]))
		return 0, nil
	case "isRowSelected":
		if t := s.table(str(0)); t != nil && t.Selection.Selected(i(1)) && i(1) < t.Rows {
			return 1, nil
		}
		return 0, nil
	case "updateAppropriateCitySelection":
		if o.syncTableCities == nil {
			return 0, errors.New("missing active city selection owner")
		}
		return 0, o.syncTableCities(s.table(str(0)).selectedNames(i(1), i(2)))
	case "getTableNumRows", "setTableRowHeight":
		t := s.table(str(0))
		if method == "setTableRowHeight" && o.rescaleTableRows != nil {
			enabled, err := o.rescaleTableRows()
			if err != nil {
				return 0, err
			}
			if enabled {
				changed, err := t.rescaleRows(i(1), i(2))
				if changed {
					o.hierarchyDirty = true
				}
				return 0, err
			}
		}
		if t == nil {
			if method == "getTableNumRows" {
				return 0, nil
			}
			return 0, fmt.Errorf("%s requires an existing table %q", method, str(0))
		}
		if method == "setTableRowHeight" {

			return 0, nil
		}
		return int64(t.Rows), nil
	case "getScreenGroup":
		return int64(s.Group), nil
	case "isRequiredForcedRedraw":
		if s.ForcedRedraw {
			return 1, nil
		}
		return 0, nil
	case "getCurrentTime":
		if o.showTimers.now == nil {
			return 0, errors.New("missing application millisecond clock")
		}
		return int64(o.showTimers.now()), nil
	case "setLeaderheadMood", "performLeaderheadAction", "leaderheadKeyInput":
		return 0, o.leaderCommand(s, str(0), method, i(1))
	case "setLeaderheadAdvisor":

		return 0, nil
	case "getPythonFileID":
		return int64(s.ID), nil
	case "getXResolution", "getYResolution", "centerX", "centerY":
		if o.clientWidth == 0 || o.clientHeight == 0 {
			return 0, errors.New("CyGInterfaceScreen needs the mapped client's dimensions")
		}
		switch method {
		case "getXResolution":
			return int64(o.clientWidth), nil
		case "getYResolution":
			return int64(o.clientHeight), nil
		case "centerX":
			return int64(o.clientWidth-1024)/2 + int64(i(0)), nil
		default:
			return int64(o.clientHeight-768)/2 + int64(i(0)), nil
		}
	}
	if method == "showScreen" && hide != nil {

		if !s.mainInterface {
			if err := o.CloseScreenGroup(s.Group, hide); err != nil {
				return 0, err
			}
			s, staged = o.findScreen(handle)
			if s == nil {
				return 0, errors.New("incoming screen retired by its group close")
			}
		}
		if !s.Active {
			*text = s.SoundScript
		}
	}
	if method == "setDying" && b(0) && o.beforeScreenDying != nil {
		if err := o.beforeScreenDying(); err != nil {
			return 0, err
		}

		s, staged = o.findScreen(handle)
		if s == nil {
			return 0, errors.New("setDying source retired by its callback")
		}
	}
	s = o.writableScreen(handle, s, staged)
	var w ScreenWidget
	switch method {
	case "setMinimapMap":
		if s.Minimap.surface == nil {
			if err := o.setMinimapMap(s, i(0), i(1), i(2), a[3].([]byte), [4]int32{i(4), i(5), i(6), i(7)}, a[8].(float64)); err != nil {
				return 0, err
			}
		}
	case "initMinimap":
		if s.Minimap.surface != nil {
			return 0, nil
		}
		if e := o.initMinimap(s, a); e != nil {
			return 0, e
		}
	case "updateMinimapVisibility":
		if s.Minimap.surface == nil {
			return 0, nil
		}
		if o.minimapShown == nil {
			return 0, errors.New("minimap visibility has no live interface")
		}
		shown, e := o.minimapShown()
		if e != nil {
			return 0, e
		}
		s.Minimap.Hidden = !shown
	case "setMinimapSectionOverride", "updateMinimapSection":
		whole, outside := true, true
		if method == "setMinimapSectionOverride" {
			s.Minimap.Override = minimap.Edges{Left: float32(a[0].(float64)), Top: float32(a[1].(float64)), Right: float32(a[2].(float64)), Bottom: float32(a[3].(float64))}
		} else {
			whole, outside = b(0), b(1)
		}
		if e := o.updateMinimapSection(s, whole, outside); e != nil {
			return 0, e
		}
	case "setMinimapMode":
		if s.Minimap.surface == nil {
			return 0, nil
		}
		s.Minimap.Mode = i(0)
	case "setMinimapNoRender":
		if s.Minimap.surface == nil || s.Minimap.NoRender == b(0) {
			return 0, nil
		}
		s.Minimap.NoRender = b(0)
	case "setMainInterface":
		s.mainInterface = b(0)
		if s.mainInterface && !s.mainSlot {

			if o.mainScreen() == nil {
				s.mainSlot = true

				index := slices.Index(o.screenOrder, handle)
				o.screenOrder = slices.Delete(slices.Clone(o.screenOrder), index, index+1)
			}
		}
	case "showScreen":
		if !s.Active {
			d := s.activityRoot()
			d.Activation++
			d.ScreenActive = true
			if err := s.activity.append(ActivityOp{Kind: ActivityScreenShow, Target: d.Ref, Node: d, Value: true}); err != nil {
				return 0, err
			}
			s.activation++
		}
		s.Active = true
		s.closeRequested = false
		s.PopupState = i(0)
		s.PassInput = b(1)
	case "setRenderInterfaceOnly":
		s.InterfaceOnly = b(0)
	case "setScreenGroup":
		s.Group = i(0)
	case "setCloseOnEscape":
		s.CloseOnEscape = b(0)
	case "setAlwaysShown":
		s.AlwaysShown = b(0)
	case "setPersistent":
		s.Persistent = b(0)
	case "setDying":

		s.closeRequested = b(0)
	case "hideScreen":
		if !s.Active {
			return 0, nil
		}
		records := uint64(1)
		records += s.movieRetireCount()
		if err := s.activity.admit(records); err != nil {
			return 0, err
		}
		s.retireMovie()
		if err := s.activity.failure(); err != nil {
			return 0, err
		}
		d := s.activityRoot()
		d.ScreenActive = false
		if err := s.activity.append(ActivityOp{Kind: ActivityScreenHide, Target: d.Ref, Node: d}); err != nil {
			return 0, err
		}
		s.Active = false
		s.closeRequested = true
	case "deleteWidget":
		pos, ok := s.named[str(0)]
		if !ok {
			return 0, nil
		}
		s.removeBranch(pos)
	case "hide", "show", "hideEndTurn", "showEndTurn":
		hidden := method == "hide" || method == "hideEndTurn"
		idx, found := s.named[str(0)]
		if !found && (method == "hide" || method == "show") && str(0) == "Background" {
			hidden := method == "hide"
			if err := s.activity.append(ActivityOp{Kind: ActivityShowWrite, Target: ActivityRef{Screen: handle}, Value: !hidden}); err != nil {
				return 0, err
			}
			if hidden == s.RootHidden {
				return 0, nil
			}
			s.RootHidden = hidden
			s.rootRevision++
			break
		}
		if !found || !s.setHidden(idx, hidden) {
			return 0, nil
		}
		if !o.hierarchyDirty && (method == "hide" || method == "show") && s.retainedLeaf(idx) {
			o.repaint(handle, idx)
			return 0, nil
		}
	case "registerHideList":
		names := a[0].([]string)
		count := i(1)
		group := i(2)
		if group < 0 {
			return 0, errors.New("negative hide-list group")
		}
		if int64(count) > int64(len(names)) {
			return 0, errors.New("hide-list count exceeds provided names")
		}
		var captured []capturedControl
		for _, name := range names[:max(count, 0)] {
			if idx, ok := s.named[name]; ok {
				captured = append(captured, capturedControl{name, s.Widgets[idx].allocation})
			}
		}
		if s.hideLists == nil {
			s.hideLists = map[int32][]capturedControl{}
		}
		s.hideLists[group] = captured
	case "hideList":

		if s.activity != nil {
			for _, ref := range s.hideLists[i(0)] {
				if idx, ok := s.named[ref.name]; ok && s.Widgets[idx].allocation == ref.allocation {
					return 0, s.activity.reject(ErrActivityConditionalShown)
				}
			}
		}
		changed := false
		for _, ref := range s.hideLists[i(0)] {
			idx, ok := s.named[ref.name]
			if !ok || s.Widgets[idx].allocation != ref.allocation {
				continue
			}
			changed = s.setHidden(idx, true) || changed
		}
		if !changed {
			return 0, nil
		}
	case "showWindowBackground":
		s.Background = b(0)
	case "enableWorldSounds":

	case "setForcedRedraw":
		s.ForcedRedraw = b(0)
	case "setStyle":
		idx, found := s.named[str(0)]
		if !found {
			return 0, nil
		}
		if o.lookupStyle == nil {
			return 0, errors.New("GFC has no active theme lookup")
		}
		style, err := o.lookupStyle(str(1))
		if err != nil {
			return 0, err
		}
		if style == nil || s.Widgets[idx].NamedStyle == *style {
			return 0, nil
		}
		if old := s.Widgets[idx].Edit; old != nil {
			data, characters, multiline, err := style.EditLimits()
			if err != nil {
				return 0, err
			}
			if multiline {
				return 0, errors.New("mutable Screen Edit needs the multiline text receiver for this style")
			}
			edit := *old
			edit.DataSize, edit.StyleMaximum = data, characters
			s.serial++
			edit.generation = s.serial
			edit.Source = nil
			s.Widgets[idx].Edit = &edit
		}
		s.Widgets[idx].NamedStyle = *style
	case "setSound":
		s.SoundScript = str(0)
	case "setSoundId":
		s.SoundID = i(0)
	case "setDimensions":
		r := rect(0)

		if r.Width < 0 {
			r.X, r.Width = 0, o.clientWidth
		}
		if r.Height < 0 {
			r.Y, r.Height = 0, o.clientHeight
		}
		s.Rect = r
	case "addStackedBarGFC", "addStackedBarGFCAt":
		start := 1
		if method == "addStackedBarGFCAt" {
			w.Parent = str(1)
			start++
		}
		count := i(start + 4)
		if count < 0 {
			return 0, errors.New("negative stacked bar segment count")
		}
		w.Kind, w.Name, w.Rect, w.Action = "StackedBar", str(0), rect(start), action(start+5)
		w.Bar = &StackedBar{Count: count}
		if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_DefaultControl_Style"); err != nil {
			return 0, err
		}
	case "setStackedBarColors", "setStackedBarColorsAlpha", "setStackedBarColorsRGB", "setBarPercentage":
		changed, e := o.updateBar(s, method, a)
		if changed {
			o.repaint(handle, s.named[str(0)])
		}
		return 0, e
	case "addTableHeaderGFC":
		if index, found := s.named[str(0)]; found {
			w := &s.Widgets[index]
			if t := w.Table; t != nil {
				changed, layout := t.replaceHeader(i(2), str(1), t.Columns, t.Header)
				o.modelDirty = o.modelDirty || changed
				o.hierarchyDirty = o.hierarchyDirty || layout
			} else if l := w.List; l != nil {
				changed, _ := l.replaceHeader(i(2), str(1), 0, false)
				o.modelDirty = o.modelDirty || changed
			}
		}
		return 0, nil
	case "addSimpleTableControlGFC":
		w.Name, w.Kind, w.Rect, w.Style = str(0), "Table", rect(1), i(5)
		w.Table = &Table{Simple: true, GridFlags: 0x500, tableHeaders: tableHeaders{headerCount: 1, Column: make(map[int32]TableColumn)}, Cells: make(map[TablePosition]TableCell)}
		if err := o.setTableStyle(&w); err != nil {
			return 0, err
		}
	case "addItemToTableGFC", "commitTableRow":
		t := s.table(str(0))
		if t == nil {
			return 0, nil
		}
		if method == "addItemToTableGFC" {
			s.stagedTableItems = append(s.stagedTableItems, str(1))
			o.modelDirty = true
			return 0, nil
		}
		if err := t.commitItems(s.stagedTableItems); err != nil {
			return 0, err
		}
		s.stagedTableItems = nil
		o.hierarchyDirty = true
		return 0, nil
	case "attachTableControlGFC", "addTableControlGFC", "addTableControlGFCWithHelp":
		col, header := 1, 6
		if method == "attachTableControlGFC" {
			col, header = 2, 3
			w.Name, w.Parent, w.AutoPlaced = str(1), str(0), true
		} else {
			w.Name, w.Rect = str(0), rect(2)
		}
		columns := i(col)
		if w.AutoPlaced {
			columns = max(1, columns)
		}
		if columns < 0 || !w.AutoPlaced && (i(header+2) < 0 || i(header+3) < 0) {
			return 0, errors.New("invalid table dimensions")
		}
		w.Kind, w.Style, w.SelectionDisabled = "Table", i(header+4), true
		w.Table = &Table{Columns: columns, Rows: 1, FirstAppend: true, Header: b(header), ImageWidth: i(header + 2), ImageHeight: i(header + 3), tableHeaders: tableHeaders{Column: make(map[int32]TableColumn)}, Cells: make(map[TablePosition]TableCell)}
		if b(header + 1) {
			w.Table.GridFlags = 0x500
		}
		if method == "addTableControlGFCWithHelp" {
			w.Help = str(11)
		}
		if err := o.setTableStyle(&w); err != nil {
			return 0, err
		}
	case "addDropDownBoxGFC", "attachDropDownBoxGFC":
		var err error
		w, err = o.newPullDown()
		if err != nil {
			return 0, err
		}
		if method == "attachDropDownBoxGFC" {
			w.Parent, w.Name, w.AutoPlaced, w.AutoExpand = str(0), str(1), true, b(2)
		} else {
			w.Name, w.Rect.X, w.Rect.Y, w.Rect.Width = str(0), i(1), i(2), i(3)
			w.Font, w.Action = i(7), action(4)
		}
	case "addPullDownString":
		d := s.pullDown(str(0))
		if d == nil {
			return 0, nil
		}
		d.add(PullDownItem{str(1), i(2), i(3)}, b(4))
	case "addSlider", "attachSlider":
		at := 0
		attached := method == "attachSlider"
		if attached {
			at = 1
		}

		slider := ScreenSlider{Length: i(at + 3), Value: i(at + 5), Minimum: i(at + 6), Maximum: i(at + 7), Vertical: b(at + 11)}
		if attached {
			slider.Length = max(1, slider.Length)
		}
		var err error
		w, err = o.newSlider(slider)
		if err != nil {
			return 0, err
		}
		w.Name, w.Action = str(at), action(at+8)
		if attached {
			w.Parent, w.AutoPlaced = str(0), true
			width, height := w.Slider.Metrics.ExplicitFootprint(slider.Vertical, slider.Length)
			if width > math.MaxInt32 || height > math.MaxInt32 {
				return 0, errors.New("attached slider preferred size outside signed coordinates")
			}
			w.Rect = Rect{Width: int32(width), Height: int32(height)}
		} else {
			w.Rect.X, w.Rect.Y = i(1), i(2)
		}
	case "addGraphWidget":
		graph, err := o.newGraph(a)
		if err != nil {
			return 0, err
		}
		w = graph
	case "addGraphLayer", "addGraphData", "clearGraphData", "setGraphLabelX", "setGraphLabelY", "setGraphXDataRange", "setGraphYDataRange", "setGraphGrid":
		changed, err := o.updateGraph(s, method, a)
		if !changed || err != nil {
			return 0, err
		}
		o.repaint(handle, s.named[str(0)])
		return 0, nil
	case "addListBoxGFC", "attachListBoxGFC":
		w = ScreenWidget{Kind: "TextList", List: &TextList{Selected: -1, tableHeaders: tableHeaders{headerCount: 1}}}
		if method == "attachListBoxGFC" {
			w.Parent, w.Name, w.Help, w.Style, w.AutoPlaced = str(0), str(1), str(2), i(3), true
		} else {
			w.Name, w.Help, w.Rect, w.Style = str(0), str(1), rect(2), i(6)
		}
		if err := o.setTableStyle(&w); err != nil {
			return 0, err
		}
	case "appendListBoxString", "appendListBoxStringNoUpdate", "prependListBoxString", "setListBoxStringGFC", "clearListBoxGFC", "updateListBox", "enableSelect", "setSelectedListBoxStringGFC":
		if !s.updateTextList(method, a) {
			return 0, nil
		}
	case "selectRow":
		t := s.table(str(0))
		if t == nil || i(1) < 0 || i(1) >= t.Rows {
			return 0, nil
		}
		t.Selection.selectRow(i(1), b(2))
		s.serial++
		t.Selection.ensureVisible(s.serial, o.view.Load().Revision()+1)
		o.hierarchyDirty = true
		return 0, nil
	case "attachControlToTableCell":
		changed, err := s.attachTableControl(str(0), str(1), TablePosition{Column: i(3), Row: i(2)})
		if changed {
			o.hierarchyDirty = true
		}
		return 0, err
	case "enableGridlines":
		if t := s.table(str(0)); t != nil && t.setGrid(b(1), b(2)) {
			o.hierarchyDirty = true
		}
		return 0, nil
	case "setTableColumnRightJustify":
		t := s.table(str(0))
		if t == nil {
			return 0, nil
		}
		if t.Simple {
			col, changed := t.rightJustifySimple(i(1))
			o.modelDirty = o.modelDirty || changed
			o.hierarchyDirty = o.hierarchyDirty || changed && col < t.Columns
			return 0, nil
		}
		fallthrough
	case "setTableTextKey", "enableSort", "setTableColumnHeader", "appendTableRow", "setTableNumRows", "setTableText", "setTableInt", "setTableDate":
		result, changed, err := s.updateTable(method, a)
		if changed {
			o.hierarchyDirty = true
		}
		return result, err
	case "addMultiListControlGFC", "addMultiListControlGFCAt", "attachMultiListControlGFC":
		var found bool
		var err error
		w, found, err = o.newMultiList(s, method, a)
		if err != nil || !found {
			return 0, err
		}
	case "clearMultiList", "selectMultiList", "appendMultiListButton", "disableMultiListButton", "enableMultiListPulse":
		changed, err := s.updateList(method, str(0), a)
		if err != nil || !changed {
			return 0, err
		}
	case "addCheckBoxGFC", "addCheckBoxGFCAt":
		shift := 0
		if method == "addCheckBoxGFCAt" {
			shift = 1
			w.Parent, w.Option = str(0), b(12)
		}
		w.Kind, w.Name, w.Art, w.HighlightArt = "ArtCheck", str(shift), str(shift+1), str(shift+2)
		w.Rect, w.Action, w.Style = rect(shift+3), action(shift+7), i(shift+10)
	case "setHelpTextArea":
		coord := func(index int) int32 { return int32(float32(a[index].(float64))) }
		next := HelpArea{Configured: true, Width: coord(0), X: coord(2), Y: coord(3), Floating: b(5), Style: s.Help.Style, Text: s.Help.Text}
		if !s.Help.Configured && o.lookupStyle != nil {
			style, err := o.lookupStyle("SF_CtrlTheme_Civ4_Control_Panel_HudHelp_Style")
			if err != nil {
				return 0, err
			}
			if style == nil {
				return 0, errors.New("active theme has no HudHelp panel style")
			}
			next.Style = *style
		}
		if next == s.Help {
			return 0, nil
		}
		s.Help = next
	case "setHelpTextString":
		text := str(0)
		visible := text != ""
		if !s.Help.Configured {
			return 0, nil
		}
		var local HelpSource
		if visible && s.mainSlot {
			var err error
			local, err = o.localWidgetHelp()
			if err != nil {
				return 0, err
			}
		}
		if s.Help.Text == text && s.Help.Visible == visible && s.Help.HelpSource == local {
			return 0, nil
		}
		s.Help.Text, s.Help.Visible, s.Help.HelpSource = text, visible, local
		o.recordPaint(PaintTarget{Owner: handle, help: true}, nil)
		return 0, nil
	case "addModelGraphicGFC":
		if o.modelSource == nil {
			return 0, errors.New("model graphic lacks active SDK environment")
		}
		model, e := o.modelSource()
		if e != nil {
			return 0, e
		}
		scale := float32(a[11].(float64))
		if math.IsInf(float64(scale), 0) {
			return 0, errors.New("unrepresentable model scale")
		}
		w = ScreenWidget{Kind: "ModelGraphic", Name: str(0), Art: str(1), Rect: rect(2), Action: action(6), Model: &model, ModelParams: [3]float32{float32(a[9].(float64)), float32(a[10].(float64)), scale}}
	case "addToModelGraphicGFC", "changeModelGraphicTextureGFC", "setModelGraphicRotationRateGFC":
		n, found := s.named[str(0)]
		if !found || s.Widgets[n].Model == nil {
			return 0, fmt.Errorf("%s needs a live model graphic %q", method, str(0))
		}
		m := s.Widgets[n].Model
		switch method {
		case "addToModelGraphicGFC":
			m.Attachments = append(m.Attachments, str(1))
		case "changeModelGraphicTextureGFC":
			m.Texture = str(1)
		case "setModelGraphicRotationRateGFC":
			rate := float32(a[1].(float64))
			if math.IsInf(float64(rate), 0) {
				return 0, errors.New("unrepresentable model rotation rate")
			}
			m.Rate = rate
		}
		if err := s.privateModelWrite(s.Widgets[n]); err != nil {
			return 0, err
		}
	case "addPlotGraphicGFC":
		w = ScreenWidget{Kind: "PlotGraphic", Name: str(0), Rect: rect(1), Action: action(8),
			Plot: &PlotGraphic{PlotPoint: a[5].(PlotPoint), Distance: i(6), RenderUnits: b(7)}}
	case "addSpaceShipWidgetGFC":
		if o.shipSource == nil {
			return 0, errors.New("spaceship preview has no SDK source")
		}
		model, err := o.shipSource(i(5), i(6))
		if err != nil {
			return 0, err
		}
		if model.Ship == nil {
			return 0, errors.New("spaceship preview lacks component")
		}
		w = ScreenWidget{Kind: "ModelGraphic", Name: str(0), Rect: rect(1), Action: action(7), Model: &model}
	case "addBonusGraphicGFC", "addImprovementGraphicGFC":
		if o.infoSource == nil {
			return 0, errors.New("Civilopedia info preview has no active SDK source")
		}
		kind := InfoGraphicBonus
		if method == "addImprovementGraphicGFC" {
			kind = InfoGraphicImprovement
		}
		model, err := o.infoSource(kind, i(1), b(12))
		if err != nil {
			return 0, err
		}
		if model.Info == nil || model.Info.Kind != kind || model.Info.Type != i(1) {
			return 0, errors.New("Civilopedia info preview lacks matching SDK art")
		}
		if model.Info.Show == WidgetShowNone {

			return 0, nil
		}
		if model.Info.Show != WidgetShowLand && model.Info.Show != WidgetShowWater {
			return 0, errors.New("unknown SDK Civilopedia widget visibility")
		}
		var params [3]float32
		for n := range params {
			params[n] = float32(a[9+n].(float64))
			if math.IsInf(float64(params[n]), 0) {
				return 0, errors.New("unrepresentable Civilopedia info preview argument")
			}
		}
		w = ScreenWidget{Kind: "ModelGraphic", Name: str(0), Art: model.Info.NIF, Rect: rect(2), Action: action(6), Model: &model, ModelParams: params, ModelBackground: b(12)}
	case "addBuildingGraphicGFC":
		if o.buildingSource == nil {
			return 0, errors.New("building preview has no active SDK source")
		}
		model, err := o.buildingSource(i(1), b(12))
		if err != nil {
			return 0, err
		}
		if model.Building == nil {
			return 0, errors.New("building preview lacks art")
		}
		var params [3]float32
		for n := range params {
			params[n] = float32(a[9+n].(float64))
			if math.IsInf(float64(params[n]), 0) {
				return 0, errors.New("unrepresentable building preview argument")
			}
		}
		w = ScreenWidget{Kind: "ModelGraphic", Name: str(0), Art: model.Building.NIF, Rect: rect(2), Action: action(6), Model: &model, ModelParams: params, ModelBackground: b(12)}
	case "addSpecificUnitGraphicGFC", "addUnitGraphicGFC":
		var unit UnitPortrait
		var e error
		offset := 2
		if method == "addSpecificUnitGraphicGFC" {
			if o.portraitLookup == nil {
				return 0, errors.New("unit portrait has no active SDK source")
			}
			unit, e = o.portraitLookup(i(1), i(2))
			offset++
		} else {
			if o.portraitTypeLookup == nil {
				return 0, errors.New("unit preview has no SDK art catalog")
			}
			unit, e = o.portraitTypeLookup(i(1))
		}
		if e != nil {
			return 0, e
		}
		var params [3]float32
		for n := range params {
			params[n] = float32(a[offset+7+n].(float64))
			if math.IsInf(float64(params[n]), 0) {
				return 0, errors.New("unrepresentable portrait argument")
			}
		}
		if unit.Invocation != nil {
			if o.privateModels == nil {
				return 0, errors.New("ordinary UnitPortrait has no bound shared PrivateScene lifecycle")
			}
			if unit.TypeOnly != (method == "addUnitGraphicGFC") {
				return 0, errors.New("UnitPortrait invocation differs from its factory source")
			}

			if _, err := unit.Invocation.Prepare(b(offset+10), params[2]); err != nil {
				return 0, err
			}
		}
		w = ScreenWidget{Kind: "UnitPortrait", Name: str(0), Rect: rect(offset), Action: action(offset + 4), Portrait: &unit, ModelParams: params, ModelBackground: b(offset + 10)}
	case "addFlagWidgetGFC":
		if o.flagLookup == nil {
			return 0, errors.New("player flag has no SDK appearance source")
		}
		flag, e := o.flagLookup(i(5))
		if e != nil {
			return 0, e
		}
		w = ScreenWidget{Kind: "Flag", Name: str(0), Rect: rect(1), Action: action(6), Flag: &flag}
	case "setImageButton":
		w = ScreenWidget{Kind: "ArtButton", Name: str(0), Art: str(1), Rect: rect(2), Action: action(6)}

		if w.Name == "EndTurnButton" {
			w.EndTurnButton = true
			w.EndState = "Gray"
			w.HiddenEndState = "Gray"
		}
	case "setImageButtonAt":
		w = ScreenWidget{Kind: "ArtButton", Name: str(0), Parent: str(1), Art: str(2), Rect: rect(3), Action: action(7)}
	case "moveBackward", "moveForward":
		pos, ok := s.named[str(0)]
		if !ok {
			return 0, nil
		}
		changed, err := s.stepSibling(pos, method == "moveForward")
		if err != nil || !changed {
			return 0, err
		}
	case "setState", "enable", "setHitTest", "changeImageButton", "changeDDSGFC", "setActivation", "setPanelColor", "setViewMin", "setFocus", "moveToFront", "moveToBack":
		if !s.updateControl(method, str(0), a) {
			return 0, nil
		}
		if method == "setActivation" {
			o.modelDirty = true
			return 0, nil
		}
	case "addScrollPanel":
		w = ScreenWidget{Kind: "ScrollPanel", Name: str(0), Text: str(1), Rect: rect(2), Style: i(6), Scroll: true, ViewMin: [2]int32{-1, -1}}
		if o.lookupStyle != nil {
			style, err := o.lookupStyle("GFC_Control_DefaultControl_Style")
			if err != nil {
				return 0, err
			}
			if style == nil {
				return 0, errors.New("scroll panel has no active Form style")
			}
			w.ScrollFormMargin, err = style.FormMargin()
			if err != nil {
				return 0, err
			}

			if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_StandardScrollPanel_Style"); err != nil {
				return 0, err
			}
		}
	case "attachPanel":
		w = ScreenWidget{Kind: "Panel", Parent: str(0), Name: str(1), Text: str(2), Help: str(3), Vertical: b(4), Scroll: b(5), Style: i(6), AutoPlaced: true}
	case "attachPanelAt":
		w = ScreenWidget{Kind: "Panel", Parent: str(0), Name: str(1), Text: str(2), Help: str(3), Vertical: b(4), Scroll: b(5), Style: i(6), Rect: rect(7), Action: action(11)}
		if idx, ok := s.named[w.Parent]; ok {
			w.Unplaced = s.Widgets[idx].Kind != "ScrollPanel"
		}
	case "addDDSGFCAt":
		w = ScreenWidget{Kind: "Image", bitmapAt: true, Name: str(0), Parent: str(1), Art: str(2), Rect: rect(3), Action: action(7), Option: b(10)}
	case "addPanel":
		w = ScreenWidget{Kind: "Panel", Name: str(0), Text: str(1), Help: str(2), Vertical: b(3), Scroll: b(4), Rect: rect(5), Style: i(9)}
	case "playMovie":

		path := str(0)
		if path == "" {
			return 0, nil
		}
		box := [4]int32{}
		for n := range box {
			v := math.Trunc(float64(float32(a[n+1].(float64))))
			if v < math.MinInt32 || v > math.MaxInt32 {
				return 0, errors.New("movie rectangle outside the native signed coordinate range")
			}
			box[n] = int32(v)
		}
		w = ScreenWidget{Kind: "Image", Art: path, Rect: Rect{box[0], box[1], box[2], box[3]}}
		if !strings.Contains(path, ".dds") {
			w.Kind = "BinkMovie"
			if box[0] < 0 || box[1] < 0 {
				if o.interfaceGraphic == nil {
					return 0, errors.New("centered Bink needs the active InterfaceArt registry")
				}
				background, err := o.interfaceGraphic("INTERFACE_BLACK")
				if err != nil {
					return 0, err
				}
				w.MovieBackground = background
			}
			records := uint64(1)
			records += s.movieRetireCount()
			if err := s.activity.admit(records); err != nil {
				return 0, err
			}
			s.retireMovie()
		}
	case "addReligionMovieWidgetGFC":
		w = ScreenWidget{Kind: "ModelMovie", Name: str(0), Art: str(1), Rect: rect(2), Action: action(6)}
	case "addLeaderheadGFC":
		w = ScreenWidget{Kind: "Leaderhead", Name: str(0), Subject: i(1), Attitude: i(2), Rect: rect(3), Action: action(7)}
	case "changeDrawControl":
		index, ok := s.named[str(0)]
		if !ok || s.Widgets[index].Drawing == nil {
			return 0, fmt.Errorf("changeDrawControl requires a live DrawControl %q", str(0))
		}
		if w := &s.Widgets[index]; w.Art != str(1) {
			w.Art = str(1)
			o.repaint(handle, index)
		}
		return 0, nil
	case "addDrawControl", "addDrawControlAt":
		art := 1
		if method == "addDrawControlAt" {
			art = 2
			w.Parent = str(1)
		}
		w.Kind, w.Name, w.Art = "DrawControl", str(0), str(art)
		w.Rect, w.Action = rect(art+1), action(art+5)
		w.Drawing = &Drawing{mask: 1, buckets: 1}
	case "addLineGFC", "removeLineGFC":
		index, changed, err := o.updateDrawing(s, str(0), method, str(1), a)
		if changed {
			o.repaint(handle, index)
		}
		return 0, err
	case "addDDSGFC":
		w = ScreenWidget{Kind: "Image", Name: str(0), Art: str(1), Rect: rect(2), Action: action(6)}
	case "attachMultilineText":
		w = ScreenWidget{Kind: "MultilineText", Parent: str(0), Name: str(1), Text: str(2), AutoPlaced: true, Action: action(3), Justify: i(6)}
	case "addMultilineText":
		w = ScreenWidget{Kind: "MultilineText", Name: str(0), Text: str(1), Rect: rect(2), Action: action(6), Justify: i(9)}
	case "attachSeparator":

		w = ScreenWidget{Kind: "Spacer", Parent: str(0), AutoPlaced: true}
		if b(2) {
			w.Rect.Height = i(3)
		} else {
			w.Rect.Width = i(3)
		}
	case "attachLabel":
		caption := str(2)

		if !strings.HasPrefix(caption, "<font=") {
			caption = "<font=2>" + caption + "</font>"
		}
		w = ScreenWidget{Kind: "Label", Parent: str(0), Name: str(1), Text: caption, AutoPlaced: true, Justify: 1}
	case "attachButtonGFC":

		w = ScreenWidget{Kind: "Button", AutoPlaced: true, Parent: str(0), Name: str(1), Text: str(2), Action: action(3)}
		if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_StandardButton_Style"); err != nil {
			return 0, err
		}
	case "attachTextGFC":

		w = ScreenWidget{Kind: "ActionText", AutoPlaced: true, Parent: str(0), Name: str(1), Text: str(2), Font: i(3), Action: action(4), Justify: 1}
	case "attachCheckBoxGFC":

		w = ScreenWidget{Kind: "ArtCheck", AutoPlaced: true, Parent: str(0), Name: str(1), Art: str(2), HighlightArt: str(3), ImageSize: [2]int32{i(4), i(5)}, Action: action(6), Style: i(9)}
		if len(w.Art) <= 3 {
			w.Art = ""
		}
		if len(w.HighlightArt) <= 3 {
			w.HighlightArt = ""
		}
		if style := theme.ButtonFactoryStyle(w.Style); style != "" {
			if err := o.applyNamedStyle(&w.NamedStyle, style); err != nil {
				return 0, err
			}
		}
	case "attachImageButton":

		w = ScreenWidget{Kind: "ArtButton", AutoPlaced: true, Parent: str(0), Name: str(1), Art: str(2), ButtonSize: i(3), Action: action(4)}
	case "modifyString", "modifyLabel":
		idx, found := s.named[str(0)]
		if !found {
			return 0, nil
		}
		target := &s.Widgets[idx]

		if method == "modifyLabel" && target.Kind != "Label" {
			return 0, fmt.Errorf("modifyLabel requires a GLabel at %q", str(0))
		}
		if method == "modifyString" && target.Kind != "ActionText" && target.Kind != "Button" {
			return 0, nil
		}
		if target.Text == str(1) {
			return 0, nil
		}
		target.Text = str(1)
		if target.Kind == "Label" && !target.AutoPlaced {
			o.repaint(handle, idx)
			return 0, nil
		}
	case "setToolTipAlignment":
		idx, ok := s.named[str(0)]
		if !ok || s.Widgets[idx].ToolTip == "" {
			return 0, nil
		}

		flags := [...]uint32{5, 5, 5, 5, 5, 2, 0x22, 0x82, 10, 0x48, 0x18, 8, 9, 0x81, 0x21, 1}
		var next uint32
		if n := i(1); n >= 0 && int(n) < len(flags) {
			next = flags[n]
		}
		if s.Widgets[idx].ToolTipAlignment != next {
			s.Widgets[idx].ToolTipAlignment = next
			o.modelDirty = true
		}
		return 0, nil
	case "setLabel", "setLabelAt", "setText", "setTextAt", "setHelpLabel":
		kind := "Label"
		if method == "setText" || method == "setTextAt" {
			kind = "ActionText"
		}
		w = ScreenWidget{Kind: kind, Name: str(0), Parent: str(1), Text: str(2), Justify: i(3), Rect: Rect{X: i(4), Y: i(5)}, Z: a[6].(float64), Font: i(7)}
		if method == "setHelpLabel" {
			w.HelpLabel = true
			w.ToolTip = str(8)
			if w.ToolTip != "" {
				if err := o.applyNamedStyle(&w.ToolTipStyle, "GFC_Control_StandardToolTip_Style"); err != nil {
					return 0, err
				}
			}
		} else {
			w.Action = action(8)
		}
		w.pointAt = method == "setTextAt" || method == "setLabelAt"
		if method == "setTextAt" && !strings.HasPrefix(w.Text, "<font=") {

			w.Text = "<font=2>" + w.Text + "</font>"
		}
		if kind == "ActionText" {
			if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_LabelButton_Style"); err != nil {
				return 0, err
			}
		}

		if method == "setText" || method == "setLabel" || method == "setHelpLabel" {
			w.Group, w.Parent = w.Parent, ""
		}

		if method == "setLabel" && w.Name == "EndTurnText" {
			width, height := s.Rect.Width, s.Rect.Height
			if width == 0 {
				width = o.clientWidth
			}
			if height == 0 {
				height = o.clientHeight
			}
			h := int64(height) - int64(w.Rect.Y) - 32
			if h > math.MaxInt32 {
				return 0, errors.New("EndTurn text exceeds native height")
			}

			if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_DefaultControl_Style"); err != nil {
				return 0, err
			}
			w.EndTurnText = true
			w.Rect.X = 0
			w.Rect.Width = width
			w.Rect.Height = int32(max(int64(0), h))
		}
		if kind == "Label" && !w.EndTurnText {

			if !strings.HasPrefix(w.Text, "<font=") {
				w.Text = "<font=2>" + w.Text + "</font>"
			}
			if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_StandardLabel_Style"); err != nil {
				return 0, err
			}
		}
	case "setEndTurnState":
		pos, found := s.named[str(0)]
		if !found {
			return 0, nil
		}
		target := &s.Widgets[pos]
		switch {
		case target.EndTurnText:
			if target.Text == str(1) {
				return 0, nil
			}
			target.Text = str(1)
		case target.EndTurnButton:
			state := str(1)
			if state != "Green" && state != "Red" && state != "Gray" {
				return 0, nil
			}
			if target.EndRevision == math.MaxUint64 {
				return 0, errors.New("end turn state generation overflow")
			}
			target.EndRevision++
			target.EndState = state
			if target.Hidden {
				target.HiddenEndRevision = target.EndRevision
				target.HiddenEndState = state
			}
		default:
			return 0, nil
		}
		o.repaint(handle, pos)
		return 0, nil
	case "moveItem", "setPanelSize":
		pos, found := s.named[str(0)]
		if !found {
			return 0, nil
		}
		target := &s.Widgets[pos]
		if method == "setPanelSize" {
			size := rect(1)
			if size.Width < 0 || size.Height < 0 {
				return 0, errors.New("negative panel size")
			}
			if size == target.Rect {
				return 0, nil
			}
			target.Rect = size
		} else {
			x, y := math.Trunc(a[1].(float64)), math.Trunc(a[2].(float64))
			if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 {
				return 0, errors.New("widget move outside native coordinates")
			}
			if target.Rect.X == int32(x) && target.Rect.Y == int32(y) && target.Z == a[3].(float64) {
				return 0, nil
			}
			target.Rect.X, target.Rect.Y, target.Z = int32(x), int32(y), a[3].(float64)
		}
	case "addEditBoxGFC":
		w = ScreenWidget{Kind: "Edit", Name: str(0), Rect: rect(1), Action: action(5)}
		if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_StandardEdit_Style"); err != nil {
			return 0, err
		}
		data, characters, multiline, err := w.NamedStyle.EditLimits()
		if err != nil {
			return 0, err
		}
		if multiline {
			return 0, errors.New("mutable Screen Edit needs the multiline text receiver for this style")
		}

		w.Edit = &ScreenEdit{Maximum: 256, DataSize: data, StyleMaximum: characters}
	case "setEditBoxMaxCharCount":
		index, found := s.named[str(0)]
		if !found || s.Widgets[index].Edit == nil {
			return 0, nil
		}
		field := &s.Widgets[index]
		edit := *field.Edit
		maximum := int(i(1))
		edit.Preferred = i(2)
		if maximum <= 0 {
			edit.Maximum = 0
		} else if EditUnits(field.Text) <= maximum {
			edit.Maximum = maximum
		}
		if edit == *field.Edit {
			return 0, nil
		}
		if edit.InputLimit() != field.Edit.InputLimit() {
			s.serial++
			edit.generation = s.serial
			edit.Source = nil
		}
		field.Edit = &edit
		o.repaint(handle, index)
		return 0, nil
	case "setEditBoxString":
		index, ok := s.named[str(0)]
		if !ok {
			return 0, nil
		}
		field := &s.Widgets[index]
		if field.Edit == nil || !field.Edit.acceptReplacement(field.Text, str(1)) {
			return 0, nil
		}
		edit := *field.Edit
		edit.Source = nil
		s.serial++
		edit.generation = s.serial
		edit.Replacement = s.serial
		field.Text, field.Edit = str(1), &edit
		o.repaint(handle, index)
		return 0, nil
	case "setExitText":

		w = ScreenWidget{Kind: "Button", Text: str(0), Rect: Rect{X: i(2), Y: i(3)}, ExitButton: true}
		if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_StandardButton_Style"); err != nil {
			return 0, err
		}
	case "setButtonGFC":
		w = ScreenWidget{Kind: "Button", Name: str(0), Text: str(1), Art: str(2), Rect: rect(3), Action: action(7), Style: i(10)}
		if style := theme.ButtonFactoryStyle(w.Style); style != "" {
			if err := o.applyNamedStyle(&w.NamedStyle, style); err != nil {
				return 0, err
			}
		}
	}
	if w.Kind == "MultilineText" {
		if err := o.applyNamedStyle(&w.NamedStyle, "SF_CtrlTheme_Civ4_Control_Edit_StaticEdit_Style"); err != nil {
			return 0, err
		}
	}

	if w.Kind == "ArtButton" && !w.AutoPlaced && !w.EndTurnButton {
		if err := o.applyNamedStyle(&w.NamedStyle, "GFC_Control_LabelButton_Style"); err != nil {
			return 0, err
		}
	}
	if (w.Kind == "Panel" || w.AutoPlaced && (w.Kind == "Label" || w.Kind == "ArtButton" || w.Kind == "ActionText")) && o.lookupStyle != nil {
		style := theme.PanelFactoryStyle(w.Style)
		if w.AutoPlaced && w.Kind != "Panel" {
			style = "GFC_Control_StandardLabel_Style"
			if w.Kind == "ArtButton" || w.Kind == "ActionText" {
				style = "GFC_Control_LabelButton_Style"
			}
		}
		st, err := o.lookupStyle(style)
		if err != nil {
			return 0, err
		}
		if st != nil {
			w.NamedStyle = *st
		}
	}
	if w.Kind != "" {
		w.ordinaryRootBand = (method == "setLabel" && !w.EndTurnText) || w.HelpLabel || (w.Kind == "Image" && (method == "addDDSGFC" || method == "playMovie"))

		if w.Kind == "Image" && (method == "addDDSGFC" || method == "playMovie") {
			if w.Rect.Width < 0 {
				w.Rect.Width = o.clientWidth
			}
			if w.Rect.Height < 0 {
				w.Rect.Height = o.clientHeight
			}
		}

		if method == "addMultiListControlGFCAt" || method == "addDrawControlAt" {

			ext := w.Parent + "_FXS_ScrollPanel_Magic_Ext"
			if pos, ok := s.named[ext]; ok && s.Widgets[pos].Kind == "ScrollPanel" {
				w.Parent = ext
			} else if _, ok := s.named[w.Parent]; !ok && w.Parent != "Background" {
				return 0, nil
			}
		}
		if w.AutoPlaced {

			if _, ok := s.named[w.Parent+"_FXS_ScrollPanel_Magic_Ext"]; ok {
				w.Parent += "_FXS_ScrollPanel_Magic_Ext"
			} else if _, ok := s.named[w.Parent]; !ok {
				return 0, nil
			}
		}
		switch method {
		case "attachLabel", "attachTextGFC", "attachCheckBoxGFC", "attachImageButton", "attachListBoxGFC", "addStackedBarGFCAt", "addCheckBoxGFCAt", "attachPanel", "attachPanelAt", "addDDSGFCAt", "setImageButtonAt", "setTextAt", "setLabelAt":
			if w.Parent != "" && w.Parent != "Background" {
				if _, ok := s.named[w.Parent]; !ok {
					return 0, nil
				}
			}
		}

		if (w.Kind == "Panel" && !w.AutoPlaced) || w.bitmapAt {
			r, err := fixedDescriptorRect(w.Rect)
			if err != nil {
				return 0, fmt.Errorf("%s %q: %w", w.Kind, w.Name, err)
			}
			w.Rect = r
		}

		pos, exists := s.named[w.Name]
		if exists && (w.Parent == "" || w.Parent == "Background") && (w.Kind == "Panel" || w.Kind == "ScrollPanel") {
			o.rootCandidate = handle
		}
		reuseLabel := !o.hierarchyDirty && exists && (method == "setLabel" || method == "setText") && s.canRepaintLabel(pos, w)
		if err := s.put(w); err != nil {
			return 0, err
		}
		if w.Kind == "BinkMovie" {
			s.movieAllocation = s.serial
			if o.movieCloseAction != nil && w.Rect == (Rect{-1, -1, -1, -1}) && len(s.Widgets) > 1 {
				prev := s.Widgets[len(s.Widgets)-2]
				if prev.Kind == "Button" && prev.Action.Type == *o.movieCloseAction && prev.Parent == w.Parent {
					s.movieFallback = prev.allocation
				}
			}
		}
		if reuseLabel {
			last := len(s.Widgets) - 1
			if pos != last {
				if o.shiftedLeaves == nil {
					o.shiftedLeaves = make(map[uint64]int)
				}
				if first, ok := o.shiftedLeaves[handle]; !ok || pos < first {
					o.shiftedLeaves[handle] = pos
				}
			}
			o.repaint(handle, last)
			return 0, nil
		}
	}
	o.hierarchyDirty = true
	return 0, nil
}

var ErrRetiredScreenInput = errors.New("screen input refers to a retired control")

type ScreenEvent struct {
	PopupQueue PopupQueueHelpContext `json:",omitempty"`
	WidgetHelp WidgetHelpText        `json:",omitempty"`

	Link               *LinkEvent   `json:",omitempty"`
	Alternate          bool         `json:",omitempty"`
	Toggle             *bool        `json:",omitempty"`
	TableCell          bool         `json:",omitempty"`
	TableSort          *int32       `json:",omitempty"`
	PullDownIndex      *int32       `json:",omitempty"`
	SliderStop         *int32       `json:",omitempty"`
	TextList           bool         `json:",omitempty"`
	Cell               *CellAddress `json:",omitempty"`
	Option             bool         `json:",omitempty"`
	ID                 int32
	Name               string
	Action             WidgetAction
	PythonResult       int32
	SDKHandled, Closed bool
	CloseRequested     bool `json:",omitempty"`
	handle, activation uint64
}

func (i Input) HoverIdentity() (uint64, uint64, uint64) {
	if i.IsForm() {
		f := i.Frame.forms[i.Dialog]
		if f.Minimized {
			if f.SDKBuilt && f.Serial != 0 && i.Control == 0 {
				return i.Dialog, f.Serial, 0
			}
			return 0, 0, 0
		}
		if i.Control < 0 || i.Control >= len(f.Buttons) {
			return 0, 0, 0
		}
		return i.Dialog, f.Serial, uint64(i.Control) + 1
	}
	if i.Frame != nil {
		if d := i.Frame.dialogs[i.Dialog]; d != nil && d.Native != nil && i.Control >= 0 && i.Control < len(d.Nodes) {
			return i.Dialog, 1, d.Nodes[i.Control].inputGeneration
		}
	}
	if !i.IsScreen() {
		return 0, 0, 0
	}
	s := i.Frame.screens[i.Dialog]
	if i.Control < 0 || i.Control >= len(s.Widgets) {
		return 0, 0, 0
	}
	return i.Dialog, s.activation, s.Widgets[i.Control].allocation
}
func (i Input) IsScreen() bool { return i.Frame != nil && i.Frame.screens[i.Dialog] != nil }
func (o *Owner) ScreenInput(i Input) (*ScreenEvent, error) {
	if !o.active {
		return nil, errors.New("screen click outside current SDK transaction")
	}
	if i.IsScreenEdit() {
		return nil, o.acceptScreenEdit(i)
	}
	event, err := o.resolveScreenTarget(i, false)
	if err != nil {
		return nil, err
	}
	s, staged := o.findScreen(i.Dialog)
	shown := i.Frame.screens[i.Dialog].Widgets[i.Control]
	idx := s.inputSlot(i.Control, shown)
	if idx < 0 {
		return nil, ErrRetiredScreenInput
	}
	if shown.ExitButton {

		_, err := o.ScreenCall(i.Dialog, "setDying", []any{true})
		return nil, err
	}
	if i.Cell == nil && !i.Alternate && shown.Kind == "ArtCheck" {

		s = o.writableScreen(i.Dialog, s, staged)
		on := !s.Widgets[idx].Checked
		s.Widgets[idx].Checked, event.Toggle = on, &on
		o.hierarchyDirty = true
		return event, nil
	}
	if event.TableCell {
		if staged {
			live := s.Widgets[idx]
			if !live.Table.sameCell(shown.Table, TablePosition{event.Cell.Ordinal, event.Cell.Row}) || live.Table.Simple && live.SelectionDisabled {
				return nil, ErrRetiredScreenInput
			}
		}
		s = o.writableScreen(i.Dialog, s, staged)
		t := s.Widgets[idx].Table
		pos := event.Cell
		if t.Selection.plainClick(pos.Ordinal, pos.Row) {
			s.serial++
			t.Selection.ensureVisible(s.serial, o.view.Load().Revision()+1)
			o.hierarchyDirty = true
		}

		if t.Simple {
			return nil, nil
		}
		return event, nil
	}
	if event.TableSort != nil {
		s = o.writableScreen(i.Dialog, s, staged)
		t := s.Widgets[idx].Table
		if t.sortBy(*event.TableSort) {
			s.serial++
			t.Selection.ensureVisible(s.serial, o.view.Load().Revision()+1)
			t.sortRevision = s.serial
		}
		o.hierarchyDirty = true

		return nil, nil
	}
	if event.PullDownIndex != nil {
		s = o.writableScreen(i.Dialog, s, staged)
		s.Widgets[idx].PullDown.Selected = *event.PullDownIndex
		o.hierarchyDirty = true
		return event, nil
	}
	if event.SliderStop != nil {
		if s.Widgets[idx].Slider.Value == *event.SliderStop {
			return nil, nil
		}
		s = o.writableScreen(i.Dialog, s, staged)
		s.Widgets[idx].Slider.Value = *event.SliderStop
		o.hierarchyDirty = true
		return event, nil
	}
	if !event.TextList {
		return event, err
	}
	list := s.Widgets[idx].List

	if !s.Widgets[idx].SelectionDisabled && list.Active && list.Selected == event.Cell.Ordinal {
		return nil, nil
	}
	s = o.writableScreen(i.Dialog, s, staged)
	s.Widgets[idx].List.selectRow(event.Cell.Ordinal)
	o.hierarchyDirty = true
	return event, nil
}

func (o *Owner) HoverAction(i *Input) (*ScreenEvent, bool) {
	if o == nil || i == nil {
		return nil, false
	}
	if i.IsForm() {
		return i.popupHover(o.Snapshot())
	}
	if i.Frame != nil {
		if d := i.Frame.dialogs[i.Dialog]; d != nil && d.Native != nil {
			return o.nativeHoverTarget(i)
		}
	}
	e, err := o.resolveScreenTarget(*i, true)
	return e, err == nil
}
func (o *Owner) resolveScreenTarget(i Input, hover bool) (*ScreenEvent, error) {
	return o.view.Load().resolveScreenTarget(i, hover)
}

func (s *Screen) inputSlot(hint int, shown ScreenWidget) int {
	if hint >= 0 && hint < len(s.Widgets) && s.Widgets[hint].allocation == shown.allocation {
		return hint
	}
	if shown.Name != "" {
		if pos, ok := s.named[shown.Name]; ok && s.Widgets[pos].allocation == shown.allocation {
			return pos
		}
		return -1
	}
	for i := range s.Widgets {
		if s.Widgets[i].allocation == shown.allocation {
			return i
		}
	}
	return -1
}

func (current *Frame) screenInputPair(i Input) (old, now *Screen, a, b ScreenWidget, err error) {
	if !i.IsScreen() || current == nil || current.source != i.Frame.source {
		err = errors.New("screen input outside current world")
		return
	}
	old, now = i.Frame.screens[i.Dialog], current.screens[i.Dialog]
	if now == nil || !old.Active || !now.Active || old.activation != now.activation || i.Control < 0 || i.Control >= len(old.Widgets) {
		err = ErrRetiredScreenInput
		return
	}
	a = old.Widgets[i.Control]
	pos := now.inputSlot(i.Control, a)
	if pos < 0 {
		err = ErrRetiredScreenInput
		return
	}
	b = now.Widgets[pos]
	return
}

func (current *Frame) resolveScreenTarget(i Input, hover bool) (*ScreenEvent, error) {
	old, now, a, b, err := current.screenInputPair(i)
	if err != nil {
		return nil, err
	}
	if hover && b.ExitButton {
		return nil, ErrRetiredScreenInput
	}
	if i.Link != nil {
		return resolveStaticEditLink(i, old, now, a, b, hover)
	}

	artAlternate := i.Alternate && (b.Kind == "ArtButton" || b.Kind == "ArtCheck")
	if artAlternate || a.HasAttachedAction() && b.HasAttachedAction() {
		if i.Cell != nil || a.Kind != b.Kind || a.Action != b.Action || a.Option != b.Option || !sameWidgetBranch(old, now, a, b, hover) {
			return nil, ErrRetiredScreenInput
		}
		return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: b.Action, Option: b.Option, Alternate: i.Alternate, WidgetHelp: b.WidgetHelp}, nil
	}
	if i.Alternate && (i.Cell == nil || b.Multi == nil) {
		return nil, ErrRetiredScreenInput
	}
	if i.Cell != nil {
		if a.Table != nil || b.Table != nil {
			col := i.Cell.Ordinal
			if i.Cell.Row >= 0 {
				if a.Table == nil || b.Table == nil || !sameWidgetBranch(old, now, a, b, hover) {
					return nil, ErrRetiredScreenInput
				}
				pos := TablePosition{col, i.Cell.Row}
				if !b.Table.sameCell(a.Table, pos) || b.Table.Simple && (hover || b.SelectionDisabled) {
					return nil, ErrRetiredScreenInput
				}
				current := b.Table.Cells[pos]
				addr := *i.Cell
				return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: current.Action, Cell: &addr, TableCell: true}, nil
			}
			if hover || i.Cell.Row != -1 || a.Table == nil || b.Table == nil || !a.Table.SortEnabled || !b.Table.SortEnabled || !a.Table.Header || !b.Table.Header || col < 0 || col >= a.Table.Columns || col >= b.Table.Columns || !sameWidgetBranch(old, now, a, b, false) {
				return nil, ErrRetiredScreenInput
			}
			return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, TableSort: &col}, nil
		}
		if a.List != nil || b.List != nil {
			prior, ok := a.List.at(i.Cell.Ordinal)
			live, found := b.List.at(i.Cell.Ordinal)
			if !ok || !found || prior.birth != live.birth || !sameWidgetBranch(old, now, a, b, hover) {
				return nil, ErrRetiredScreenInput
			}
			addr := *i.Cell
			return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: live.Action, Cell: &addr, TextList: true}, nil
		}
		previous, ok := a.Multi.item(*i.Cell)
		next, live := b.Multi.item(*i.Cell)
		if !ok || !live || !hover && (previous.Disabled || next.Disabled) || previous.birth != next.birth || !sameWidgetBranch(old, now, a, b, hover) {
			return nil, ErrRetiredScreenInput
		}
		address := *i.Cell
		return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: next.Action, Option: next.Option, Alternate: i.Alternate, Cell: &address}, nil
	}
	if b.PullDown != nil {
		if a.PullDown == nil || !sameWidgetBranch(old, now, a, b, hover) {
			return nil, ErrRetiredScreenInput
		}
		event := &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: b.Action, WidgetHelp: b.WidgetHelp}
		if !hover {
			previous, ok := a.PullDown.at(i.Value)
			current, exists := b.PullDown.at(i.Value)
			if !ok || !exists || previous != current {
				return nil, ErrRetiredScreenInput
			}
			value := i.Value
			event.PullDownIndex = &value
		}
		return event, nil
	}
	if b.Slider != nil {
		if a.Slider == nil || !sameWidgetBranch(old, now, a, b, hover) || !hover && (i.Value < b.Slider.Minimum || i.Value > b.Slider.Maximum) {
			return nil, ErrRetiredScreenInput
		}
		event := &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: b.Action, WidgetHelp: b.WidgetHelp}
		if !hover {
			value := i.Value
			event.SliderStop = &value
		}
		return event, nil
	}
	passive := hover && (a.HasLabelHelp() && b.HasLabelHelp() || a.Kind == "StackedBar" && b.Kind == "StackedBar")
	if (!passive && b.Kind != "Button" && b.Kind != "ActionText" && b.Kind != "ArtButton" && b.Kind != "ArtCheck" && b.Kind != "ModelGraphic" && b.Kind != "UnitPortrait" && b.Kind != "Flag") || !sameWidgetBranch(old, now, a, b, hover) {
		return nil, ErrRetiredScreenInput
	}
	return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID, Name: b.Name, Action: b.Action, Option: b.Option, WidgetHelp: b.WidgetHelp}, nil
}

func (o *Owner) ActivationSound(handle uint64) (string, error) {
	s, _ := o.findScreen(handle)
	if !o.active || s == nil {
		return "", errors.New("missing screen sound source")
	}
	if s.Active {
		return "", nil
	}
	return s.SoundScript, nil
}

func (o *Owner) ScreenSound(handle uint64) (int32, error) {
	s, _ := o.findScreen(handle)
	if !o.active || s == nil {
		return -1, errors.New("missing screen audio receiver")
	}
	return s.SoundID, nil
}

func (o *Owner) CloseScreen(handle uint64) error {
	s, staged := o.findScreen(handle)
	if !o.active || s == nil || !s.Active {
		return errors.New("cannot close an inactive GFC screen")
	}
	s = o.writableScreen(handle, s, staged)
	d := s.activityRoot()
	d.ScreenActive = false
	if err := s.activity.append(ActivityOp{Kind: ActivityScreenHide, Target: d.Ref, Node: d}); err != nil {
		return err
	}
	s.Active = false
	s.closeRequested = true
	s.SoundID = -1
	o.hierarchyDirty = true
	return nil
}

func (f *Frame) BlocksWorldInput() bool {
	if f == nil {
		return false
	}
	for _, s := range f.screens {
		if s.Active && !s.PassInput {
			return true
		}
	}
	for _, d := range f.dialogs {
		if d.TakesFocus && d.enabled() {
			return true
		}
	}
	return f.BlocksScreenKeys()
}

func (f *Frame) BlocksScreenKeys() bool {
	if f == nil {
		return false
	}
	for _, q := range f.forms {
		if !q.Minimized {
			return true
		}
	}
	return f.HasVisibleModalTab()
}

func (f *Frame) HasVisibleModalTab() bool {
	for _, d := range f.dialogs {
		if d.Modal && d.enabled() {
			return true
		}
	}
	return false
}

func (f *Frame) HasVisibleControls() bool {
	if f == nil {
		return false
	}
	for _, d := range f.dialogs {
		if d.enabled() {
			return true
		}
	}
	if len(f.forms) > 0 {
		return true
	}
	for _, s := range f.screens {
		if s.Active {
			return true
		}
	}
	return false
}

func (f *Frame) InputScreenIDs() []int32 {
	if f == nil {
		return nil
	}
	var ids []int32
	for _, handle := range f.screenOrder {
		if s := f.screens[handle]; s != nil && s.Active && !s.PassInput && !s.mainSlot {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

func (o *Owner) NonpassingScreen() bool {
	for _, handle := range o.screenOrder {
		s, _ := o.findScreen(handle)
		if s != nil && s.Active && !s.PassInput {
			return true
		}
	}
	return false
}

func (o *Owner) mainScreen() *Screen {
	for _, s := range o.screenChanges {
		if s != nil && s.mainSlot {
			return s
		}
	}
	if f := o.view.Load(); f != nil {
		for id, s := range f.screens {
			if _, replaced := o.screenChanges[id]; !replaced && s.mainSlot {
				return s
			}
		}
	}
	return nil
}
func (o *Owner) MainMinimapReceiver() (screen, widget bool) {
	exists, surface := o.MainMinimap()
	return exists, surface != nil
}

func (o *Owner) UpdateScreens(visit func(int32) error) error {
	return o.visitScreens(func(s *Screen) error { return visit(s.ID) })
}
func (o *Owner) visitScreens(visit func(*Screen) error) error {
	if main := o.mainScreen(); main != nil && main.Active {
		if e := visit(main); e != nil {
			return e
		}
	}
	for i := 0; i < len(o.screenOrder); i++ {
		s, _ := o.findScreen(o.screenOrder[i])
		if s != nil && !s.mainSlot && s.Active {
			if e := visit(s); e != nil {
				return e
			}
		}
	}
	return nil
}
