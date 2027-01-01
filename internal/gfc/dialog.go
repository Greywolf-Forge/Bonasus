package gfc

import (
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/minimap"
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strings"
	"sync/atomic"
)

type Callback struct{ Module, Function, Payload string }

type PortraitRig struct {
	KFM                          string
	ForegroundNIF, ForegroundKFM string `json:",omitempty"`
}

type PortraitMotion struct {
	PortraitRig
	Action             int32
	Idle, FamilyIdle   uint16
	Screen, Allocation uint64 `json:",omitempty"`
	Revision           uint64
}

type TreeCell struct {
	Icon                         string
	Depth, Width                 int32
	Branch, Collapsed, Alternate bool
}

type Node struct {
	PortraitMotion                                PortraitMotion `json:",omitzero"`
	PortraitModel, PortraitBackdrop               string         `json:",omitempty"`
	WidgetOption                                  bool
	WidgetAction                                  *WidgetAction `json:",omitempty"`
	TreeCell                                      *TreeCell     `json:",omitempty"`
	PrivateModel                                  *ScreenWidget `json:",omitempty"`
	NativeAction                                  *NativeAction `json:"-"`
	Bounds                                        *Rect         `json:",omitempty"`
	StretchImage                                  bool          `json:",omitempty"`
	Spin                                          *TabSpinBox   `json:",omitempty"`
	NamedStyle                                    theme.Style   `json:"-"`
	Kind, Name, Text, Description, Style, Tooltip string
	Parent                                        int
	Section                                       bool
	EmptyColumns, columnChildren                  int32
	Layout, Flags, Items                          []string
	Action                                        Callback
	Disabled                                      bool
	FocusNext, FocusPrevious                      string
	NoMouseHit, NoFocusAcquisition                bool
	inputGeneration                               uint64
	EditReplacement                               uint64
	LabelWrapWidth                                int32 `json:",omitempty"`
	SliderWidth                                   int32
	SliderWidthSet                                bool
	SpacerExtent                                  int32
	SpacerFromTheme                               bool
	Value, Minimum, Maximum                       int32
	RadioGroup                                    int
	RadioChoice, RadioSelection                   int32
}
type Dialog struct {
	Native                          *NativeRoot `json:",omitempty"`
	WindowStyle, TabStyle, Backdrop theme.Style `json:"-"`
	Tool                            *ToolDialog
	Title                           string
	Flags                           [2]bool
	Modal, Expanding, Disabled      bool

	TakesFocus bool

	AboveInterface bool
	ActiveTab      int32
	PageRevision   uint64

	rootHideGeneration, pageHideGeneration uint64
	Width, Height, Column, NumColumns      int32
	WindowX, WindowY                       int32
	Positioned                             bool
	Nodes                                  []Node

	controls, layouts map[string]int
}

func (d *Dialog) enabled() bool {
	if d == nil {
		return false
	}
	if d.Tool != nil {
		return !d.Tool.Hidden
	}
	return !d.Disabled
}

func (d *Dialog) clone() *Dialog {
	out := *d
	out.Tool = d.Tool.clone()
	if d.Native != nil {
		native := *d.Native
		native.models = slices.Clone(d.Native.models)
		for i := range native.models {
			native.models[i] = cloneNativeModel(native.models[i])
		}
		out.Native = &native
	}
	out.controls = maps.Clone(d.controls)
	out.layouts = maps.Clone(d.layouts)
	out.Nodes = slices.Clone(d.Nodes)
	for i := range out.Nodes {
		n := &out.Nodes[i]
		if n.TreeCell != nil {
			cell := *n.TreeCell
			n.TreeCell = &cell
		}
		if n.WidgetAction != nil {
			action := *n.WidgetAction
			n.WidgetAction = &action
		}
		if n.PrivateModel != nil {
			model := cloneNativeModel(*n.PrivateModel)
			n.PrivateModel = &model
		}
		if n.Bounds != nil {
			bounds := *n.Bounds
			n.Bounds = &bounds
		}
		if n.Spin != nil {
			spin := *n.Spin
			n.Spin = &spin
		}
		n.Layout = slices.Clone(n.Layout)
		n.Flags = slices.Clone(n.Flags)
		n.Items = slices.Clone(n.Items)
	}
	return &out
}
func (n Node) LabelDefaultSize() bool {
	return n.Kind == "Label" && slices.Contains(n.Flags, "CF_LABEL_DEFAULTSIZE")
}

func (d *Dialog) append(n Node) {
	if n.Section {
		d.Nodes = append(d.Nodes, n)
		return
	}
	switch n.Kind {
	case "VBox", "HBox":
		d.layouts[n.Name] = len(d.Nodes)
	case "Spacer":
	default:
		d.controls[n.Name] = len(d.Nodes)
	}
	d.Nodes = append(d.Nodes, n)
}
func (d *Dialog) parent(name string) (int, error) {
	i, ok := d.controls[name]
	if !ok {
		i, ok = d.layouts[name]
	}
	if ok {
		switch d.Nodes[i].Kind {
		case "TabItem", "Panel", "TitledPanel", "ScrollPanel", "VBox", "HBox":
			return i, nil
		}
	}
	return 0, fmt.Errorf("GFC parent %q is not an attached container", name)
}

type frameSource struct {
	mark           byte
	activity       *activityFeed
	modelTerminals atomic.Uint64
}

type Frame struct {
	screenOrder      []uint64
	activitySequence uint64
	modelTerminals   uint64
	tabFocus         PaintTarget
	focusRevision    uint64
	rootCandidate    uint64
	labelOrder       *LabelOrder
	source           *frameSource
	revision         uint64
	fullRevision     uint64
	tabRevision      uint64
	paint            map[PaintTarget]paintRevision
	dialogs          map[uint64]*Dialog
	screens          map[uint64]*Screen
	forms            map[uint64]PopupForm
}

func (f *Frame) HasAllocation(screen uint64, name string, allocation uint64) bool {
	if f == nil || allocation == 0 {
		return false
	}
	if v := f.screens[screen]; v != nil {
		i, ok := v.named[name]
		return ok && v.Widgets[i].allocation == allocation
	}
	if d := f.dialogs[screen]; d != nil && d.Native != nil {
		for _, w := range d.Native.models {
			if w.Name == name && w.allocation == allocation {
				return true
			}
		}
	}
	return false
}

func (f *Frame) Revision() uint64 {
	if f == nil {
		return 0
	}
	return f.revision
}
func (f *Frame) Dialog(id uint64) (*Dialog, bool) {
	if f == nil {
		return nil, false
	}
	d := f.dialogs[id]
	if d == nil {
		return nil, false
	}
	return d.clone(), true
}

func (f *Frame) SameTabLayer(previous *Frame) bool {
	if !f.SameOwner(previous) || f.revision <= previous.revision ||
		f.focusRevision != previous.focusRevision || f.tabFocus != previous.tabFocus ||
		f.tabRevision == 0 || f.tabRevision > previous.revision || !f.samePopupLayer(previous) ||
		!slices.Equal(f.screenOrder, previous.screenOrder) || len(f.screens) != len(previous.screens) {
		return false
	}
	for id, before := range previous.screens {
		after := f.screens[id]
		if before == nil || after == nil || before.Active != after.Active || before.activation != after.activation ||
			before.Group != after.Group {
			return false
		}
	}
	return true
}

func (f *Frame) IDs() []uint64 { return f.dialogIDs(false) }

func (f *Frame) MountedDialogIDs() []uint64 { return f.dialogIDs(true) }

func (f *Frame) dialogIDs(includeHidden bool) []uint64 {
	if f == nil {
		return nil
	}
	var ids []uint64
	for id, d := range f.dialogs {
		if d.enabled() || (includeHidden && d.Tool == nil) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

type Owner struct {
	privateModels             *privateModelLifecycle
	activity                  *activityFeed
	activityStarted           bool
	tabFocus                  PaintTarget
	screenCursor              screenCursor
	showTimers                screenTimers
	movieCloseAction          *int32
	interfaceGraphic          func(string) (string, error)
	graphSources              func() (string, int32, int32, error)
	modelSource               func() (ModelGraphic, error)
	spaceShip                 SpaceShipSource
	shipSource                func(int32, int32) (ModelGraphic, error)
	buildingSource            func(int32, bool) (ModelGraphic, error)
	infoSource                func(InfoGraphicKind, int32, bool) (ModelGraphic, error)
	portraitLookup            PortraitLookup
	portraitTypeLookup        PortraitTypeLookup
	flagLookup                FlagLookup
	lookupColor               func(int32) ([4]float32, error)
	refreshChangedMinimap     func(*minimap.Surface) error
	plotTerritory             func(*minimap.Surface, int, float32) error
	minimapClearColor         func() ([4]float32, error)
	minimapShown              func() (bool, error)
	minimapSection            func(Minimap, bool, bool) (minimap.Section, error)
	minimapCameraMain         func() (MinimapCameraMain, error)
	minimapSelection          func() (image.Point, bool, error)
	minimapLandscape          func() (minimap.Projection, error)
	minimapBatches            map[*minimap.Surface]minimap.Batch
	minimapSize               func() (image.Point, image.Point, error)
	refreshMinimap            func(*minimap.Surface) error
	beforeScreenRegistration  func(int32) error
	beforeScreenDying         func() error
	lookupStyle               StyleLookup
	widgetHelpSource          func() (HelpSource, bool, error)
	syncTableCities           func([]string) error
	rescaleTableRows          func() (bool, error)
	view                      atomic.Pointer[Frame]
	next                      uint64
	pending                   map[uint64]*Dialog
	screenChanges             map[uint64]*Screen
	screenOrder               []uint64
	screenOrderBefore         []uint64
	clientWidth, clientHeight int32
	active                    bool
	rootCandidate             uint64
	hierarchyDirty            bool
	tabsDirty                 bool
	modelDirty                bool
	shiftedLeaves             map[uint64]int
	paint                     map[PaintTarget]*ControlSource
}

func (o *Owner) Snapshot() *Frame { return o.view.Load() }
func (o *Owner) Begin() error {
	if o.privateModels != nil && o.privateModels.failure != nil {
		return o.privateModels.failure
	}
	if o.active {
		return errors.New("nested GFC transaction")
	}
	if err := o.activity.begin(); err != nil {
		return err
	}
	if o.privateModels != nil {
		o.privateModels.changed = false
	}
	o.activityStarted = true
	if _, s := o.MainMinimap(); s != nil {
		s.Seal()
	}
	o.screenOrderBefore = o.screenOrder
	o.active = true
	o.hierarchyDirty = false
	o.tabsDirty = false
	o.modelDirty = false
	o.rootCandidate = 0
	o.shiftedLeaves = nil
	o.paint = nil
	o.tabFocus = PaintTarget{}
	o.pending = nil
	return nil
}
func (o *Owner) Finish(success bool) error {
	if m := o.privateModels; m != nil && o.active {
		if !success && m.changed && m.failure == nil {
			m.failure = errors.New("GFC transaction aborted after physical model effects; retained prefix cannot be replayed")
		}
		if m.failure != nil {
			success = false
		}
	}
	sequence, activityChanged, err := o.activity.finish(o.active && success)
	if m := o.privateModels; m != nil {
		if err != nil && m.changed {
			m.failure = errors.Join(m.failure, err)
		}
		err = errors.Join(err, m.failure)
	}
	if err != nil {
		success = false
	}
	o.showTimers.finish(o.active && success)
	defer func() { o.active = false; o.pending = nil; o.screenChanges = nil }()
	for _, b := range o.minimapBatches {
		b.Finish(success)
	}
	o.minimapBatches = nil
	if o.active && !success {
		o.screenOrder = o.screenOrderBefore
	}
	o.screenOrderBefore = nil
	if !o.active || !success || (!o.hierarchyDirty && !o.modelDirty && len(o.paint) == 0 && o.tabFocus.Owner == 0 && !activityChanged) {
		return err
	}
	base := o.view.Load()
	out := &Frame{revision: 1, activitySequence: sequence, dialogs: map[uint64]*Dialog{}, screens: map[uint64]*Screen{}}
	if base == nil {
		if o.privateModels != nil {
			out.source = o.privateModels.frame.source
		} else {
			out.source = &frameSource{activity: o.activity}
		}
	} else {
		out.source = base.source
		out.revision = base.revision + 1
		maps.Copy(out.dialogs, base.dialogs)
		maps.Copy(out.screens, base.screens)
		out.tabFocus, out.focusRevision = base.tabFocus, base.focusRevision
		out.forms = base.forms
	}
	for id, d := range o.pending {
		if d == nil {
			delete(out.dialogs, id)
		} else {
			out.dialogs[id] = d
		}
	}
	for id, screen := range o.screenChanges {
		if screen == nil {
			delete(out.screens, id)
		} else {
			screen.activity = nil
			screen.privateModels = nil
			out.screens[id] = screen
		}
	}
	if o.tabFocus.Owner != 0 {
		out.tabFocus, out.focusRevision = o.tabFocus, out.revision
	}
	out.screenOrder = o.screenOrder
	out.publishPaint(base, o)
	out.modelTerminals = out.source.modelTerminals.Load()
	o.view.Store(out)
	return nil
}
func (o *Owner) stage(id uint64, d *Dialog) {
	if o.pending == nil {
		o.pending = make(map[uint64]*Dialog)
	}
	o.pending[id] = d
}

func (o *Owner) readDialog(id uint64) *Dialog {
	if d, staged := o.pending[id]; staged {
		return d
	}
	if f := o.view.Load(); f != nil {
		return f.dialogs[id]
	}
	return nil
}

func (o *Owner) edit(id uint64) (*Dialog, error) {
	if d, ok := o.pending[id]; ok {
		if d != nil {
			return d, nil
		}
		return nil, errors.New("retired GFC dialog")
	}
	if f := o.view.Load(); f != nil {
		if d := f.dialogs[id]; d != nil {
			d = d.clone()
			o.stage(id, d)
			return d, nil
		}
	}
	return nil, errors.New("unknown GFC dialog")
}

var signatures = map[string]string{
	"setTabFocus": "sss", "setKeyFocus": "sss", "setFocus": "s", "setActivation": "ss", "setHitTest": "ss",
	"setNumColumns": "i", "addTabSection": "s", "addSectionLabel": "si", "addSectionSeparator": "i",
	"addSectionButton": "ssssi", "addSectionCheckbox": "ssssie", "addSectionRadioButton": "ssssie",
	"addSectionEditCtrl": "ssssi", "addSectionDropdown": "stsssii", "addSectionSlider": "ssssiiii",
	"getCheckBoxState": "ss", "setCheckBoxState": "sse", "getRadioButtonState": "ss", "setRadioButtonState": "sse",
	"getDropDownSelection": "ss", "setDropDownSelection": "ssi", "setEditCtrlText": "sss",
	"setSliderWidth": "si", "setEnabled": "se", "getActiveTab": "", "setActiveTab": "i",
	"enable": "e", "isEnabled": "", "toggle": "", "isNone": "", "getControlsExpanding": "",
	"getValue": "s", "getRadioValue": "s", "setRadioValue": "sf",
	"create": "sbb", "createByName": "see", "destroy": "", "setModal": "m", "setSize": "ii", "setColumnLength": "i", "setControlsExpanding": "e",
	"attachTabItem": "ss", "attachVBox": "ss", "attachHBox": "ss", "attachPanel": "ss", "attachTitledPanel": "sss", "attachSpinner": "sssssffffii", "addSectionSpinner": "ssssiffffii", "attachScrollPanel": "ss",
	"attachExpandSpacer": "s", "attachFixedSpacer": "si", "attachSpacer": "s", "attachHSeparator": "ss", "attachVSeparator": "ss", "attachLabel": "sss", "attachImage": "sss",
	"attachHSlider": "sssssiii", "attachVSlider": "sssssiii", "attachEdit": "ssssss",
	"attachRadioButton": "ssssssb", "attachCheckBox": "ssssssb", "attachButton": "ssssss", "attachDropDown": "ssstsssi",
	"setValue": "sv", "setText": "ss", "changeDropdownContents": "st",
	"setToolTip": "ss", "setStyle": "ss", "setLayoutFlag": "ss", "setControlFlag": "ss",
}

func Methods() []string {
	names := slices.Collect(maps.Keys(signatures))
	slices.Sort(names)
	return names
}

func (o *Owner) setTabStyle(id uint64, name, styleName string) error {
	d := o.readDialog(id)
	if d == nil || name == "" {
		return nil
	}
	i, ok := d.controls[name]
	if !ok {
		return nil
	}
	n := &d.Nodes[i]
	var resolved *theme.Style
	if o.lookupStyle != nil {
		var err error
		resolved, err = o.lookupStyle(styleName)
		if err != nil || resolved == nil {
			return err
		}
	}
	if n.Kind == "TabItem" || n.Kind == "ScrollPanel" {
		if resolved == nil || n.NamedStyle == *resolved {
			return nil
		}
		return o.changeTabBoxLayout(id, d, i, func(n *Node) { n.NamedStyle = *resolved; n.Style = styleName })
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	n = &d.Nodes[i]
	n.Style = styleName
	switch n.Kind {
	case "DropDown", "HSeparator", "VSeparator", "HSlider", "VSlider", "Button", "Panel", "TitledPanel", "Edit", "Label", "CheckBox", "RadioButton":
		if resolved != nil {
			n.NamedStyle = *resolved
		}
	}
	o.rebuildTabs()
	return nil
}

func (o *Owner) Invoke(id uint64, method string, args []any) (uint64, error) {
	if !o.active {
		return 0, errors.New("GFC call outside script transaction")
	}
	sig, ok := signatures[method]
	if !ok || len(sig) != len(args) {
		return 0, fmt.Errorf("invalid GFC signature for %s", method)
	}
	for i, k := range sig {
		var valid bool
		switch k {
		case 's':
			v, ok := args[i].(string)
			valid = ok && !strings.ContainsRune(v, 0)
		case 'b':
			_, valid = args[i].(bool)
		case 't':
			v, ok := args[i].([]string)
			valid = ok
			for _, s := range v {
				if strings.ContainsRune(s, 0) {
					valid = false
					break
				}
			}
		case 'f':
			switch args[i].(type) {
			case float64, int32, uint32, bool:
				valid = true
			}
		case 'v':
			if d := o.readDialog(id); d != nil {
				slot := d.namedSlot(args[0].(string), false)
				if slot >= 0 && d.Nodes[slot].Spin != nil {
					number, err := spinNumber(args[i])
					if err != nil {
						return 0, err
					}
					args[i], valid = number, true
					break
				}
			}
			number, e := tabValue(args[i])
			if e != nil {
				return 0, e
			}
			args[i] = number
			valid = true
		case 'i':
			_, valid = args[i].(int32)
		case 'm', 'e':
			switch v := args[i].(type) {
			case bool:
				valid = true
			case int32:
				valid = k == 'e' || v == 0 || v == 1
				args[i] = v != 0
			case nil:
				valid = k == 'e'
				args[i] = false
			}
		}
		if !valid {
			return 0, fmt.Errorf("invalid GFC %s argument %d", method, i+1)
		}
	}
	if method == "createByName" {
		if o.readDialog(id) != nil {
			return id, nil
		}
		id = 0
	}
	if method == "create" || method == "createByName" {
		if id != 0 || o.next == math.MaxUint64 {
			return 0, errors.New("invalid GFC dialog creation")
		}
		d := &Dialog{Title: args[0].(string), Flags: [2]bool{args[1].(bool), args[2].(bool)}, Expanding: true, NumColumns: 3, Column: 10, controls: map[string]int{}, layouts: map[string]int{}}

		if err := o.applyNamedStyle(&d.WindowStyle, "SF_CtrlTheme_Civ4_Control_Window_StandardResize_Style"); err != nil {
			return 0, err
		}
		if err := o.applyNamedStyle(&d.TabStyle, "GFC_Control_StandardTab_Style"); err != nil {
			return 0, err
		}
		o.next++
		o.stage(o.next, d)
		o.rebuildTabs()
		return o.next, nil
	}
	switch method {
	case "setRadioValue":
		return 0, o.resetRadioMember(id, args[0].(string))
	case "setEditCtrlText":
		return 0, o.sectionEditText(id, args)
	case "getCheckBoxState", "setCheckBoxState", "getRadioButtonState", "setRadioButtonState", "getDropDownSelection", "setDropDownSelection":
		return o.sectionValue(id, method, args)
	case "setNumColumns", "addTabSection", "addSectionLabel", "addSectionSeparator", "addSectionButton", "addSectionCheckbox", "addSectionRadioButton", "addSectionEditCtrl", "addSectionDropdown", "addSectionSlider", "addSectionSpinner":
		return 0, o.sectionCall(id, method, args)
	case "setLayoutFlag":
		if d := o.readDialog(id); d != nil {
			name, flag := args[0].(string), args[1].(string)

			if _, known := namedLayoutFlags[flag]; !known && name != "" {
				return 0, nil
			}
			if i, ok := d.layouts[name]; ok && boxSpacingFlag([]string{flag}) != "" {
				if boxSpacingFlag(d.Nodes[i].Layout) == flag {
					return 0, nil
				}
				return 0, o.changeTabBoxLayout(id, d, i, func(n *Node) { n.Layout = append(n.Layout, flag) })
			}
			if _, ok := d.layouts[name]; !ok {
				if _, ok = d.controls[name]; !ok && name != "" {
					return 0, nil
				}
			}
		}
	case "setStyle":
		return 0, o.setTabStyle(id, args[0].(string), args[1].(string))

	case "setControlFlag":
		if args[1].(string) == "CF_LABEL_DEFAULTSIZE" {
			d := o.readDialog(id)
			if d == nil {
				return 0, nil
			}

			i, ok := d.controls[args[0].(string)]
			if !ok || d.Nodes[i].Kind != "Label" || d.Nodes[i].LabelDefaultSize() {
				return 0, nil
			}
			d, err := o.edit(id)
			if err != nil {
				return 0, err
			}
			d.Nodes[i].Flags = append(d.Nodes[i].Flags, "CF_LABEL_DEFAULTSIZE")
			o.recordPaint(PaintTarget{Owner: id, Index: i}, nil)
			return 0, nil
		}
	case "setActivation", "setHitTest", "setFocus", "setTabFocus", "setKeyFocus":
		return 0, o.configureTabInput(id, method, args)
	case "setSliderWidth":
		d := o.readDialog(id)
		if d == nil {
			return 0, nil
		}
		slot, ok := d.controls[args[0].(string)]
		if !ok {
			return 0, nil
		}
		n := d.Nodes[slot]
		if n.Kind != "HSlider" && n.Kind != "VSlider" {
			return 0, fmt.Errorf("setSliderWidth requires a slider, got %s", n.Kind)
		}
		width := args[1].(int32)
		if n.SliderWidthSet && n.SliderWidth == width {
			return 0, nil
		}
		d, err := o.edit(id)
		if err != nil {
			return 0, err
		}
		d.Nodes[slot].SliderWidth, d.Nodes[slot].SliderWidthSet = width, true
		o.recordPaint(PaintTarget{Owner: id, Index: slot, tabSliderWidth: true}, nil)
		return 0, nil
	case "setEnabled":
		d := o.readDialog(id)
		if d == nil {
			return 0, nil
		}
		name := args[0].(string)
		i, ok := d.controls[name]
		if name == "" || !ok {
			return 0, nil
		}
		disabled := !args[1].(bool)
		if d.Nodes[i].Disabled == disabled {
			return 0, nil
		}
		d, err := o.edit(id)
		if err != nil {
			return 0, err
		}
		if d.Native != nil {
			generation, err := d.Native.freshInputIdentity()
			if err != nil {
				return 0, err
			}
			d.Nodes[i].inputGeneration = generation
		} else {
			d.Nodes[i].inputGeneration++
		}
		d.Nodes[i].Disabled = disabled
		o.recordPaint(PaintTarget{Owner: id, Index: i, tabAvailability: true}, nil)
		return 0, nil
	case "getActiveTab", "setActiveTab":
		d := o.readDialog(id)
		if d == nil {
			return 0, nil
		}
		if d.Tool != nil || d.Native != nil {
			return 0, errors.New("generic page selection requires an owned Tab")
		}
		if method == "getActiveTab" {
			return uint64(d.ActiveTab), nil
		}
		return 0, o.setTabPage(id, args[0].(int32), nil, true)
	case "enable", "toggle", "isEnabled":
		current := o.readDialog(id)
		enabled := current.enabled()
		if method == "isEnabled" {
			if enabled {
				return 1, nil
			}
			return 0, nil
		}
		want := !enabled
		if method == "enable" {
			want = args[0].(bool)
		}
		if current == nil || want == enabled {
			return 0, nil
		}
		if current.Tool != nil {
			return 0, o.ToolVisible(id, want)
		}
		d, err := o.edit(id)
		if err != nil {
			return 0, err
		}
		if want && d.Native != nil && d.Native.Timed {
			if d.Native.timeActivation == math.MaxUint64 {
				return 0, errors.New("native time activation exhausted")
			}
			d.Native.timeActivation++
		}
		d.Disabled = !want
		if !want {
			d.rootHideGeneration++
		}
		o.recordPaint(PaintTarget{Owner: id, Index: -1}, nil)
		return 0, nil
	case "getValue", "getRadioValue":
		d := o.readDialog(id)
		if d == nil {
			return 0, nil
		}
		name := args[0].(string)
		if slot := d.namedSlot(name, false); method == "getValue" && slot >= 0 && d.Nodes[slot].Spin != nil {
			return 0, errors.New("spinner query requires the typed TabNumber receiver")
		}
		return uint64(d.namedNumber(name, method == "getRadioValue")), nil
	case "isNone", "getControlsExpanding":
		d := o.readDialog(id)
		if (method == "isNone" && d == nil) || (method == "getControlsExpanding" && d != nil && d.Expanding) {
			return 1, nil
		}
		return 0, nil
	case "attachTitledPanel", "attachSpinner":
		d := o.readDialog(id)
		if d == nil {
			return 0, nil
		}
		if _, err := d.parent(args[0].(string)); err != nil {
			return 0, nil
		}
	case "destroy", "setControlsExpanding", "attachExpandSpacer", "attachFixedSpacer":
		if o.readDialog(id) == nil {
			return 0, nil
		}
	}
	d, err := o.edit(id)
	if err != nil {
		return 0, err
	}
	s := func(i int) string { return args[i].(string) }
	switch method {
	case "destroy":
		if d.Native != nil {
			return 0, o.RetireNativeRoot(id)
		}
		o.stage(id, nil)
	case "setValue", "setText", "changeDropdownContents":
		slot, e := d.updateNamed(method, s(0), args[1])
		if e != nil {
			return 0, e
		}
		if slot >= 0 {
			kind := d.Nodes[slot].Kind
			if method == "setValue" && kind == "RadioButton" {
				o.paintRadio(id, d, slot, nil)
			} else if (method == "setText" && (kind == "Edit" || kind == "TitledPanel" || kind == "Label" || kind == "Button")) || (method == "setValue" && retainedTabValue(kind)) {
				o.recordPaint(PaintTarget{Owner: id, Index: slot}, nil)
			} else {
				o.rebuildTabs()
			}
		}
		return 0, nil
	case "setModal":
		if args[0].(bool) {
			if err := o.applyNamedStyle(&d.Backdrop, "SF_CtrlTheme_Civ4_Control_Panel_Modal_Style"); err != nil {
				return 0, err
			}
		}
		d.Modal = args[0].(bool)
	case "setControlsExpanding":
		o.modelDirty = o.modelDirty || d.Expanding != args[0].(bool)
		d.Expanding = args[0].(bool)
		return 0, nil
	case "setColumnLength":
		o.modelDirty = o.modelDirty || d.Column != args[0].(int32)
		d.Column = args[0].(int32)
		return 0, nil
	case "setSize":
		w, h := args[0].(int32), args[1].(int32)
		if w <= 0 || h <= 0 {
			return 0, errors.New("GFC dimensions must be positive")
		}
		d.Width, d.Height = w, h
	case "setLayoutFlag", "setControlFlag", "setToolTip":
		if s(0) == "" {
			return 0, errors.New("empty GFC property target")
		}
		i, ok := d.layouts[s(0)]
		control, found := d.controls[s(0)]
		if found && (!ok || (method != "setLayoutFlag" && control > i)) {
			i, ok = control, true
		}
		if !ok {
			if method == "setLayoutFlag" {
				return 0, nil
			}
			return 0, fmt.Errorf("GFC %s target %q not attached", method, s(0))
		}
		n := &d.Nodes[i]
		switch method {
		case "setLayoutFlag":
			n.Layout = append(n.Layout, s(1))
		case "setControlFlag":
			n.Flags = append(n.Flags, s(1))
		case "setToolTip":
			n.Tooltip = s(1)
		}
	default:
		n := Node{Kind: strings.TrimPrefix(method, "attach"), Parent: -1}
		switch n.Kind {
		case "TabItem":
			n.Name, n.Text = s(0), s(1)
		case "ExpandSpacer", "FixedSpacer", "Spacer":
			if method == "attachSpacer" && s(0) == "" {
				return 0, errors.New("empty spacer parent")
			}
			parent, ok := d.layouts[s(0)]
			if !ok {
				return 0, nil
			}
			n.Parent, n.Kind = parent, "Spacer"
			switch method {
			case "attachSpacer":
				n.SpacerFromTheme = true
			case "attachFixedSpacer":
				n.SpacerExtent = args[1].(int32)
			case "attachExpandSpacer":
				flag := "LAYOUT_SIZE_VEXPANDING"
				if d.Nodes[parent].Kind == "HBox" {
					flag = "LAYOUT_SIZE_HEXPANDING"
				}
				n.Layout = append(n.Layout, flag)
			}
		default:
			parent, e := d.parent(s(0))
			if e != nil {
				return 0, e
			}
			n.Parent, n.Name = parent, s(1)
			switch n.Kind {
			case "Spinner":
				n.Action = Callback{s(2), s(3), s(4)}
				if e := o.tabSpin(&n, args); e != nil {
					return 0, e
				}
			case "Label", "Image", "TitledPanel":
				n.Text = s(2)
			case "CheckBox", "RadioButton", "Button", "Edit":
				n.Text = s(2)
				n.Action = Callback{s(3), s(4), s(5)}
				if (n.Kind == "CheckBox" || n.Kind == "RadioButton") && args[6].(bool) {
					n.Value = 1
				}
			case "HSlider", "VSlider":
				n.Action = Callback{s(2), s(3), s(4)}
				n.Minimum, n.Maximum, n.Value = args[5].(int32), args[6].(int32), args[7].(int32)
				if n.Minimum > n.Maximum {
					return 0, errors.New("GFC slider has an inverted range")
				}
			case "DropDown":
				n.Description = s(2)
				n.Items = slices.Clone(args[3].([]string))
				n.Action = Callback{s(4), s(5), s(6)}
				n.Value = args[7].(int32)
			}
		}
		switch n.Kind {
		case "TabItem", "ScrollPanel":
			factory := "GFC_Control_DefaultControl_Style"
			if n.Kind == "ScrollPanel" {
				factory = "GFC_Control_StandardScrollPanel_Style"
			}
			if err := o.applyNamedStyle(&n.NamedStyle, factory); err != nil {
				return 0, err
			}
		}
		if n.Kind == "HSeparator" || n.Kind == "VSeparator" {
			if err := o.applyNamedStyle(&n.NamedStyle, "GFC_Control_StandardSeparator_Style"); err != nil {
				return 0, err
			}
		}
		if n.Kind == "DropDown" {
			if err := o.tabComboStyle(&n); err != nil {
				return 0, err
			}
		}

		if n.Kind == "Panel" || n.Kind == "TitledPanel" {
			if err := o.applyNamedStyle(&n.NamedStyle, "GFC_Control_StandardPanel_Style"); err != nil {
				return 0, err
			}
		}
		if n.Kind != "Spacer" && n.Kind != "TitledPanel" && n.Kind != "Spinner" && n.Name == "" {
			return 0, errors.New("GFC control requires a name")
		}
		switch n.Kind {
		case "Button", "CheckBox", "RadioButton", "DropDown", "HSlider", "VSlider", "Spinner", "Edit":
			if n.Action.Module == "" || n.Action.Function == "" {
				return 0, errors.New("GFC input requires a callback module and function")
			}
		}
		if n.Kind == "HSlider" || n.Kind == "VSlider" {
			if err := o.applyNamedStyle(&n.NamedStyle, "GFC_Control_StandardSlider_Style"); err != nil {
				return 0, err
			}
		}
		if n.Kind == "Button" || n.Kind == "CheckBox" || n.Kind == "RadioButton" || n.Kind == "Edit" || n.Kind == "Label" {
			if err := o.applyNamedStyle(&n.NamedStyle, "GFC_Control_Standard"+n.Kind+"_Style"); err != nil {
				return 0, err
			}
		}
		d.append(n)
		if n.Kind == "RadioButton" {
			slot := len(d.Nodes) - 1
			d.registerRadio(slot, 0)
		}
	}
	o.rebuildTabs()
	return 0, nil
}

func (o *Owner) Retire() {
	o.screenCursor = screenCursor{}
	o.beforeScreenRegistration = nil
	o.beforeScreenDying = nil
	o.lookupStyle = nil
	o.plotTerritory = nil
	o.minimapClearColor = nil
	o.syncTableCities = nil
	o.rescaleTableRows = nil
	_ = o.Finish(false)
	o.activityStarted = true
	o.screenOrder = nil
	sequence, terminal := o.activity.retire()
	f := o.view.Load()
	if terminal || (f != nil && (len(f.dialogs) > 0 || len(f.screens) > 0 || len(f.forms) > 0)) {
		out := &Frame{revision: 1, fullRevision: 1, activitySequence: sequence}
		if f != nil {
			out.revision, out.fullRevision, out.source = f.revision+1, f.revision+1, f.source
		} else {
			if o.privateModels != nil {
				out.source = o.privateModels.frame.source
			} else {
				out.source = &frameSource{activity: o.activity}
			}
		}
		out.tabRevision = out.revision
		out.modelTerminals = out.source.modelTerminals.Load()
		o.view.Store(out)
	}
}
func (o *Owner) PendingSize() (dialogs, nodes int) {
	for _, d := range o.pending {
		if d != nil {
			dialogs++
			nodes += len(d.Nodes)
		}
	}
	return
}

func (o *Owner) tabComboStyle(n *Node) error {
	return o.applyNamedStyle(&n.NamedStyle, "GFC_Control_StandardComboBox_Style")
}

func (o *Owner) SetLabelWrapWidth(id uint64, name string, width int32) error {
	if !o.active || width < 0 {
		return errors.New("invalid Tab label wrap request")
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	i := d.namedSlot(name, false)
	if i < 0 || d.Nodes[i].Kind != "Label" || d.Nodes[i].NamedStyle.Name == "" {
		return fmt.Errorf("missing themed Tab label %q", name)
	}
	if d.Nodes[i].LabelWrapWidth != width {
		d.Nodes[i].LabelWrapWidth = width
		o.rebuildTabs()
	}
	return nil
}
