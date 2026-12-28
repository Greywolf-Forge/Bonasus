package gfc

import (
	"bonasusx5/internal/gfc/theme"
	"errors"
	"maps"
	"math"
	"reflect"
	"slices"
	"unicode/utf16"
)

type PopupForm struct {
	DecisionClient      [2]int32 `json:"-"`
	handle              uint64
	previousStyles      []string
	ResolutionDecision  bool        `json:",omitempty"`
	SDKBuilt            bool        `json:"-"`
	CancelOnEscape      bool        `json:",omitempty"`
	NamedStyle          theme.Style `json:"-"`
	Serial              uint64
	Header, Style, Icon string
	Content             []PopupElement
	HeaderAlign         int32
	HeaderSet           bool `json:",omitempty"`

	Size, Position       [2]int32
	HasSize, HasPosition bool
	Event, State, Scroll int32
	Buttons              []PopupButton
	Minimized            bool

	ButtonPopupType    int32
	HasButtonPopupType bool
}
type PopupElement struct {
	Literal                         bool `json:",omitempty"`
	Kind, Text, Name, Help, Art     string
	Align, Width, Height            int32
	Group, MaxChars, PreferredChars int32
	Button                          int
	PullDown                        *PullDown         `json:",omitempty"`
	Choice                          *PopupChoiceGroup `json:",omitempty"`
	Spin                            *SpinBox          `json:",omitempty"`
}

func (f PopupForm) HasHeader() bool { return f.HeaderSet || f.Header != "" }

func (f PopupForm) Clone() PopupForm {
	f.previousStyles = slices.Clone(f.previousStyles)
	f.Buttons = slices.Clone(f.Buttons)
	f.Content = slices.Clone(f.Content)
	for i := range f.Content {
		f.Content[i].PullDown = f.Content[i].PullDown.Clone()
		if c := f.Content[i].Choice; c != nil {
			copy := *c
			copy.Rows = maps.Clone(c.Rows)
			f.Content[i].Choice = &copy
		}
		if f.Content[i].Spin != nil {
			copy := *f.Content[i].Spin
			f.Content[i].Spin = &copy
		}
	}
	return f
}

func (f *PopupForm) SetWindowStyle(name string) {
	if f.Style != "" {
		f.previousStyles = append(f.previousStyles, f.Style)
	}
	f.Style = name
}

func (f *PopupForm) AddButton(b PopupButton) {
	f.Content = append(f.Content, PopupElement{Kind: "Button", Button: len(f.Buttons)})
	f.Buttons = append(f.Buttons, b)
}

type PopupButton struct {
	NamedStyle                       theme.Style `json:"-"`
	Text, Icon, Help, PythonFunction string
	ID, Layout, Justify              int32
	Action                           WidgetAction
	Option, Default                  bool
}

const widgetChooseEvent int32 = 126

func (b PopupButton) UsesSDKHelp() bool { return !b.Default && b.Help == "" }

func (b PopupButton) Selectable() bool {
	return b.Action.Type != widgetChooseEvent || (b.Option && b.ID >= 0)
}

func sameFormButton(old, now PopupForm, index int) (PopupButton, bool) {
	if index < 0 || index >= len(old.Buttons) || index >= len(now.Buttons) || old.Buttons[index] != now.Buttons[index] {
		return PopupButton{}, false
	}
	return now.Buttons[index], true
}

func (f *Frame) formCovered(id uint64) bool {
	decision := f.forms[id].ResolutionDecision
	for handle, other := range f.forms {
		if !other.Minimized && (other.ResolutionDecision && !decision || other.ResolutionDecision == decision && handle > id) {
			return true
		}
	}
	return false
}

func (i Input) popupHover(current *Frame) (*ScreenEvent, bool) {
	if !i.Frame.SameOwner(current) || current.formCovered(i.Dialog) {
		return nil, false
	}
	old := i.Frame.forms[i.Dialog]
	now, live := current.forms[i.Dialog]
	if !live || !old.SDKBuilt || !now.SDKBuilt {
		return nil, false
	}
	if old.Minimized || now.Minimized {
		if !old.Minimized || !now.Minimized || old.Serial == 0 || old.Serial != now.Serial || i.Control != 0 {
			return nil, false
		}

		for _, other := range current.forms {
			if !other.Minimized {
				return nil, false
			}
		}

		return &ScreenEvent{Action: WidgetAction{Type: 58, Data1: -1, Data2: -1}, PopupQueue: PopupQueueHelpContext{Serial: now.Serial}}, true
	}
	row, ok := sameFormButton(old, now, i.Control)
	if !ok || !row.UsesSDKHelp() {
		return nil, false
	}
	return &ScreenEvent{Action: row.Action, Option: row.Option}, true
}

func (f PopupForm) HasAutomaticOK() bool {
	return !f.ResolutionDecision && !f.Minimized && (f.State == 0 || f.State == 1) &&
		len(f.Buttons) == 1 && f.Buttons[0].Default && f.Buttons[0].ID == -1
}

func (f PopupForm) CloseEdit(group int32) (PopupElement, bool) {
	if f.HasAutomaticOK() {
		for _, el := range f.Content {
			if el.Kind == "Edit" && el.Group == group {
				return el, true
			}
		}
	}
	return PopupElement{}, false
}

type FormInput struct {
	Cancel        bool                      `json:",omitempty"`
	Choices       map[int]PopupChoiceAnswer `json:",omitempty"`
	CloseFromEdit *int32                    `json:",omitempty"`
	Edits         map[int32]string          `json:",omitempty"`
	Spins         map[int32]int32           `json:",omitempty"`
	PullDowns     map[int32]int32           `json:",omitempty"`
	Serial        uint64
	Index         int
	Expand        bool
}

func (f *Frame) samePopupLayer(previous *Frame) bool {
	return len(f.forms) == 0 && len(previous.forms) == 0 || reflect.DeepEqual(f.forms, previous.forms)
}

func (f *Frame) Forms() []PopupForm {
	if f == nil {
		return nil
	}
	keys := slices.Collect(maps.Keys(f.forms))
	slices.Sort(keys)
	out := make([]PopupForm, 0, len(keys))
	for _, id := range keys {
		q := f.forms[id]
		out = append(out, q.Clone())
	}

	slices.SortStableFunc(out, func(a, b PopupForm) int {
		if a.ResolutionDecision == b.ResolutionDecision {
			return 0
		}
		if a.ResolutionDecision {
			return 1
		}
		return -1
	})
	return out
}
func (i Input) IsForm() bool {
	if i.Frame == nil {
		return false
	}
	_, ok := i.Frame.forms[i.Dialog]
	return ok
}
func (o *Owner) FormInput(i Input) (FormInput, error) {
	v := o.view.Load()
	if i.Frame == nil || v == nil || v.source != i.Frame.source {
		return FormInput{}, ErrRetiredScreenInput
	}
	old, ok := i.Frame.forms[i.Dialog]
	now, exists := v.forms[i.Dialog]
	if !ok || !exists || old.Minimized != now.Minimized {
		return FormInput{}, ErrRetiredScreenInput
	}
	if i.CancelForm {
		if !old.CancelOnEscape || !now.CancelOnEscape || now.ResolutionDecision || now.Minimized ||
			i.Control != -1 || i.CloseFromEdit != nil || v.formCovered(i.Dialog) {
			return FormInput{}, ErrRetiredScreenInput
		}
		return FormInput{Serial: now.Serial, Index: -1, Cancel: true}, nil
	}
	if i.CloseFromEdit != nil {
		previous, was := old.CloseEdit(*i.CloseFromEdit)
		current, live := now.CloseEdit(*i.CloseFromEdit)
		if !was || !live || previous != current || i.Control != -1 ||
			old.SDKBuilt != now.SDKBuilt || old.State != now.State || !sameFormEditors(old, now) {
			return FormInput{}, ErrRetiredScreenInput
		}

		if v.formCovered(i.Dialog) {
			return FormInput{}, ErrRetiredScreenInput
		}
	} else if now.Minimized {
		return FormInput{Serial: now.Serial, Expand: true}, nil
	} else if row, ok := sameFormButton(old, now, i.Control); !ok || !row.Selectable() || v.formCovered(i.Dialog) {
		return FormInput{}, ErrRetiredScreenInput
	}
	var edits map[int32]string
	for _, part := range now.Content {
		if part.Kind != "Edit" {
			continue
		}
		if edits == nil {
			edits = make(map[int32]string)
		}
		text, ok := i.Edits[part.Group]
		if !ok {
			text = part.Text
		}
		if EditUnits(text) > int(part.MaxChars) {
			return FormInput{}, errors.New("form edit exceeds its declared maximum")
		}
		edits[part.Group] = text
	}
	var spins map[int32]int32
	for _, part := range now.Content {
		if part.Kind != "SpinBox" || part.Spin == nil {
			continue
		}
		matched := false
		for _, previous := range old.Content {
			if previous.Kind == "SpinBox" && previous.Group == part.Group && previous.Spin != nil && *previous.Spin == *part.Spin {
				matched = true
				break
			}
		}
		if !matched {
			return FormInput{}, ErrRetiredScreenInput
		}
		if spins == nil {
			spins = make(map[int32]int32)
		}
		value, ok := i.Spins[part.Group]
		if !ok {
			value = part.Spin.ReturnValue()
		}
		spins[part.Group] = value
	}
	oldPulls, newPulls := old.pullDownGroups(), now.pullDownGroups()
	if len(oldPulls) != len(newPulls) {
		return FormInput{}, ErrRetiredScreenInput
	}
	var pulls map[int32]int32
	for group, current := range newPulls {
		prior := oldPulls[group]
		if len(prior) != len(current) {
			return FormInput{}, ErrRetiredScreenInput
		}
		for index, model := range current {
			if !model.Equal(prior[index]) {
				return FormInput{}, ErrRetiredScreenInput
			}
		}
		receiver := current[len(current)-1]
		value, ok := i.PullDowns[group]
		if !ok {
			value = receiver.ReturnValue()
		}
		if !receiver.HasValue(value) {
			return FormInput{}, errors.New("popup PullDown value is not an authored item")
		}
		if pulls == nil {
			pulls = make(map[int32]int32, len(newPulls))
		}
		pulls[group] = value
	}
	for i, part := range old.Content {
		if part.Choice != nil && (i >= len(now.Content) || !part.SameChoice(now.Content[i])) {
			return FormInput{}, ErrRetiredScreenInput
		}
	}
	for i, part := range now.Content {
		if part.Choice != nil && (i >= len(old.Content) || !part.SameChoice(old.Content[i])) {
			return FormInput{}, ErrRetiredScreenInput
		}
	}
	choices, err := now.ChoiceAnswers(i.Choices)
	if err != nil {
		return FormInput{}, err
	}
	answer := FormInput{Choices: choices, Serial: now.Serial, Index: i.Control, Edits: edits, Spins: spins, PullDowns: pulls}
	if i.CloseFromEdit != nil {
		group := *i.CloseFromEdit
		answer.CloseFromEdit = &group
	}
	return answer, nil
}

func sameFormEditors(before, after PopupForm) bool {
	next := 0
	for _, el := range before.Content {
		if el.Kind != "Edit" {
			continue
		}
		for next < len(after.Content) && after.Content[next].Kind != "Edit" {
			next++
		}
		if next == len(after.Content) || after.Content[next] != el {
			return false
		}
		next++
	}
	for _, el := range after.Content[next:] {
		if el.Kind == "Edit" {
			return false
		}
	}
	return true
}

func (f PopupForm) pullDownGroups() map[int32][]*PullDown {
	var groups map[int32][]*PullDown
	for _, part := range f.Content {
		if part.Kind == "PullDown" && part.PullDown != nil {
			if groups == nil {
				groups = make(map[int32][]*PullDown)
			}
			groups[part.Group] = append(groups[part.Group], part.PullDown)
		}
	}
	return groups
}

func EditUnits(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

func FitEdit(previous, proposed string, caret, limit int) (string, int) {
	if EditUnits(proposed) <= limit {
		return proposed, caret
	}
	before, after := []rune(previous), []rune(proposed)
	caret = min(max(0, caret), len(after))
	suffix := 0
	for suffix < len(after)-caret && suffix < len(before) &&
		after[len(after)-suffix-1] == before[len(before)-suffix-1] {
		suffix++
	}
	prefix := 0
	for prefix < caret && prefix < len(before)-suffix && before[prefix] == after[prefix] {
		prefix++
	}
	end := len(after) - suffix
	room := limit
	for _, r := range after[:prefix] {
		room -= utf16.RuneLen(r)
	}
	for _, r := range after[end:] {
		room -= utf16.RuneLen(r)
	}
	accepted := prefix
	for accepted < end {
		cost := utf16.RuneLen(after[accepted])
		if cost > room {
			break
		}
		room -= cost
		accepted++
	}
	return string(after[:accepted]) + string(after[end:]), min(caret, accepted)
}

func (o *Owner) ReplaceForms(forms []PopupForm) error {
	for _, f := range o.Snapshot().Forms() {
		if f.ResolutionDecision {
			forms = append(slices.Clone(forms), f)
			break
		}
	}
	return o.replaceForms(forms)
}
func (o *Owner) replaceForms(forms []PopupForm) error {
	if o.active {
		return errors.New("cannot publish popup inventory during a Python transaction")
	}
	o.activityStarted = true
	if o.activity != nil {
		o.activity.mu.Lock()
		retired := o.activity.retired
		o.activity.mu.Unlock()
		if retired {
			return ErrActivityRetired
		}
	}
	old := o.view.Load()
	next := make(map[uint64]PopupForm, len(forms))
	type identity struct {
		serial      uint64
		application bool
	}
	known := make(map[identity]uint64)
	if old != nil {
		for key, f := range old.forms {
			known[identity{f.Serial, f.ResolutionDecision}] = key
		}
	}
	seen := make(map[identity]bool, len(forms))
	for _, f := range forms {
		if f.Serial == 0 || seen[identity{f.Serial, f.ResolutionDecision}] {
			return errors.New("invalid or duplicate native popup serial")
		}
		seen[identity{f.Serial, f.ResolutionDecision}] = true
	}
	for _, f := range forms {
		id, ok := known[identity{f.Serial, f.ResolutionDecision}]
		if !ok {
			if o.next >= math.MaxInt64 {
				return errors.New("GFC identity exhausted")
			}
			o.next++
			id = o.next
		}
		f = f.Clone()
		if err := o.applyNamedStyle(&f.NamedStyle, "Window_NoTitleBar_Style"); err != nil {
			return err
		}
		for _, name := range f.previousStyles {
			if err := o.applyNamedStyle(&f.NamedStyle, name); err != nil {
				return err
			}
		}
		if f.Style != "" {
			if err := o.applyNamedStyle(&f.NamedStyle, f.Style); err != nil {
				return err
			}
		}
		for i := range f.Content {
			part := &f.Content[i]
			if part.Choice == nil {
				continue
			}
			name := "GFC_Control_StandardCheckBox_Style"
			switch part.Kind {
			case "RadioButtons":
				name = "GFC_Control_StandardRadioButton_Style"
			case "ListBox":
				name = "Table_StandardCiv_Style"
			}
			if err := o.applyNamedStyle(&part.Choice.Style, name); err != nil {
				return err
			}
		}
		for i := range f.Buttons {
			button := &f.Buttons[i]
			name := "GFC_Control_StandardButton_Style"
			if button.Icon != "" {
				name = "SF_CtrlTheme_Civ4_Control_Button_PopupMenu_Style"
			}
			if err := o.applyNamedStyle(&button.NamedStyle, name); err != nil {
				return err
			}
		}
		f.handle = id
		next[id] = f
	}
	var frame Frame
	if old != nil {
		frame = *old
	} else if o.privateModels != nil {
		frame.source = o.privateModels.frame.source
	} else {
		frame.source = &frameSource{activity: o.activity}
	}
	frame.revision++
	frame.fullRevision = frame.revision
	frame.tabRevision = frame.revision
	frame.paint = nil
	frame.labelOrder = nil
	frame.rootCandidate = 0
	frame.forms = next
	o.view.Store(&frame)
	return nil
}
func (f PopupForm) Handle() uint64 { return f.handle }

func (f *Frame) OnlyPopupLayerToggled(previous *Frame) bool {
	return f.SameOwner(previous) && f.revision == previous.revision+1 &&
		maps.Equal(f.screens, previous.screens) && f.popupLayerToggled(previous)
}

func (f *Frame) popupLayerToggled(previous *Frame) bool {
	if (len(f.forms) == 0) == (len(previous.forms) == 0) ||
		len(f.dialogs) != 0 || len(previous.dialogs) != 0 ||
		f.activitySequence != previous.activitySequence || f.focusRevision != previous.focusRevision ||
		f.tabFocus != previous.tabFocus || !slices.Equal(f.screenOrder, previous.screenOrder) {
		return false
	}
	forms := f.forms
	if len(forms) == 0 {
		forms = previous.forms
	}
	for id, form := range forms {
		if id == 0 || form.Handle() != id {
			return false
		}
	}
	active := false
	for _, s := range f.screens {
		if s == nil {
			return false
		}
		if s.Active {

			if s.Focus != "" {
				return false
			}
			active = true
		}
	}
	return active
}
