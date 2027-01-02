//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "form.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type sdkForm struct {
	reply                      func(int32, gfc.FormInput) error
	release                    func()
	call                       *C.x5_popup_call
	view                       gfc.PopupForm
	launched, dying, launching bool
	menuImmediate              bool
	notice                     *appNotice
	sign                       *signPopup
}
type popupForms struct {
	launchingQueued bool
	nextForm        uint64
	forms           []*sdkForm
}

func (h *services) queuedPopupReady() bool {
	return !h.launchingQueued && (!h.transport.inputBatch || len(h.transport.pending) == 0)
}

func (h *services) popupCreated() error {
	return h.playScreenSound("AS2D_IF_SCREEN_UP")
}

func (h *services) launchAppForm(p gamecore.Provider, f *sdkForm) error {
	if f.view.Serial == 0 || f.view.Serial != h.nextForm+1 {
		return errors.New("invalid application popup serial")
	}
	err := h.popupCreated()
	if err == nil {
		err = h.launchFormView(p, f)
	}
	if err != nil {
		if f.release != nil {
			f.release()
		}
		return err
	}
	h.nextForm++
	h.forms = append(h.forms, f)
	return nil
}

func (h *services) dropForm(p gamecore.Provider, f *sdkForm) error {
	i := slices.Index(h.forms, f)
	if i < 0 {
		return errors.New("native popup has lost its owner")
	}
	if f.call == nil {
		h.forms = slices.Delete(h.forms, i, i+1)
		if f.release != nil {
			f.release()
			f.release = nil
		}
		return nil
	}
	var err C.x5_failure
	if C.x5_release_screen_v1(p.Handle, p.Base, f.call, &err) == 0 {
		return errors.New(C.GoString(&err.text[0]))
	}
	h.forms = slices.Delete(h.forms, i, i+1)
	C.free(unsafe.Pointer(f.call))
	f.call = nil
	return nil
}

func (h *services) clearQueuedForms(p gamecore.Provider) error {
	for _, f := range slices.Clone(h.forms) {
		if !f.launched || !f.view.Minimized || (f.view.State != 1 && f.view.State != 2) {
			continue
		}
		f.dying = true

		if !f.launching {
			if err := h.dropForm(p, f); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *services) closeForms(p gamecore.Provider) error {
	for _, f := range h.forms {
		if f.launching {
			return errors.New("closing interface during a popup launch")
		}
	}

	for len(h.forms) > 0 {
		if e := h.dropForm(p, h.forms[0]); e != nil {
			return e
		}
	}
	return nil
}
func (h *services) formViews() []gfc.PopupForm {
	out := make([]gfc.PopupForm, 0, len(h.forms))
	for _, f := range h.forms {

		if f.launched && (!f.dying || (f.notice != nil && !f.view.Minimized)) {
			out = append(out, f.view.Clone())
		}
	}
	return out
}

func OpenNextForm(p gamecore.Provider) ([]gfc.PopupForm, error) { return openForm(p, false) }

func OpenGameMenu(p gamecore.Provider) ([]gfc.PopupForm, error) { return openForm(p, true) }
func openForm(p gamecore.Provider, menu bool) (result []gfc.PopupForm, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if !menu {
		if !h.queuedPopupReady() {
			return h.formViews(), nil
		}
		h.launchingQueued = true
		defer func() { h.launchingQueued = false }()
	}
	if h.nextForm == ^uint64(0) {
		return nil, errors.New("native popup serial exhausted")
	}
	call := (*C.x5_popup_call)(C.calloc(1, C.sizeof_x5_popup_call))
	if call == nil {
		return nil, errors.New("allocating native popup")
	}
	var fail C.x5_failure
	var got C.int
	if menu {
		got = C.x5_make_menu_v1(p.Handle, p.Base, call, &fail)
	} else {
		got = C.x5_take_screen_v1(p.Handle, p.Base, 1, call, &fail)
	}
	if got == 0 {
		C.free(unsafe.Pointer(call))
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if call.info == nil {
		C.free(unsafe.Pointer(call))
		return h.formViews(), nil
	}
	return h.launchForm(p, call, !menu)
}
func (h *services) launchForm(p gamecore.Provider, call *C.x5_popup_call, queued bool) (result []gfc.PopupForm, err error) {
	var fail C.x5_failure
	var e error
	h.nextForm++
	f := &sdkForm{call: call, view: gfc.PopupForm{
		Serial: h.nextForm, SDKBuilt: true,
		ButtonPopupType: int32(call.kind), HasButtonPopupType: true,
	}}
	h.forms = append(h.forms, f)
	defer func() {
		if err != nil && f.call != nil {
			err = errors.Join(err, h.dropForm(p, f))
		}
	}()
	if err = h.popupCreated(); err != nil {
		return nil, err
	}
	var kept C.int
	h.usedButtonPopup = true
	f.launching = true
	launched := C.x5_form_launch_v1(p.Handle, p.Base, call, &kept, &fail)
	f.launching = false
	if launched == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if e = Check(p); e != nil {
		return nil, e
	}
	if kept != 0 && !f.launched {
		return nil, errors.New("GameCore retained a popup without launching its form")
	}
	if queued {
		if e = h.markPopupProcessed(p, call); e != nil {
			return nil, e
		}
	}
	if kept == 0 || f.dying {
		if e = h.dropForm(p, f); e != nil {
			return nil, e
		}
	}
	return h.formViews(), nil
}

//export x5_form_immediate
func x5_form_immediate(token C.uintptr_t, src, player unsafe.Pointer, target C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if !h.mappedClient || h.nextForm == ^uint64(0) {
		h.fail(errors.New("no live native popup receiver or exhausted serial"))
		return 0
	}
	p := activeClient.Load().provider
	call := (*C.x5_popup_call)(C.calloc(1, C.sizeof_x5_popup_call))
	if call == nil {
		h.fail(errors.New("allocating immediate popup"))
		return 0
	}
	call.owner = C.int32_t(target)
	call.player = player
	var failure C.x5_failure
	if C.x5_immediate_copy(p.Handle, p.Base, src, call, &failure) == 0 {
		C.free(unsafe.Pointer(call))
		h.fail(errors.New(C.GoString(&failure.text[0])))
		return 0
	}
	if _, e := h.launchForm(p, call, false); e != nil {
		h.fail(e)
		return 0
	}
	return 1
}
func (h *services) focusForm(p gamecore.Provider, f *sdkForm) error {
	var e C.x5_failure
	if C.x5_form_focus_v1(p.Handle, p.Base, f.call, &e) == 0 {
		return errors.New(C.GoString(&e.text[0]))
	}
	return Check(p)
}

func (h *services) canShowForm() bool {
	if h.cityScreen || (h.nonpassingScreens != nil && h.nonpassingScreens()) {
		return false
	}
	if h.diploScreen != nil {
		if view := h.diploScreen.latest.Load(); view != nil && view.open {
			return false
		}
	}
	return !h.hasOpenForm()
}

func (h *services) hasOpenForm() bool {
	return h.popupUp(nil)
}

func (h *services) popupUp(clock func() uint32) bool {
	for _, f := range h.forms {
		if !f.launched || f.view.Minimized {
			continue
		}
		if clock != nil && f.notice != nil && f.notice.timeout != 0 {
			f.checkNoticeTimeout(clock())
		}
		if !f.dying {
			return true
		}
	}
	return false
}

func (h *services) popupQueued() bool {
	for _, f := range h.forms {
		if f.view.State == 1 || f.view.State == 2 {
			return true
		}
	}
	return false
}

func minimizePopups(p gamecore.Provider) (bool, error) {
	var value C.int
	var fail C.x5_failure
	if C.x5_active_minimize_popups(p.Handle, p.Base, &value, &fail) == 0 {
		return false, errors.New(C.GoString(&fail.text[0]))
	}
	return value != 0, nil
}

func (h *services) launchFormView(p gamecore.Provider, f *sdkForm) error {
	show := f.view.State == 0 || h.canShowForm()
	if f.view.State == 2 && show {
		minimize, err := minimizePopups(p)
		if err != nil {
			return err
		}
		show = !minimize
	}
	f.launched = true

	f.view.CancelOnEscape = true
	if show {
		if err := h.expandForm(p, f); err != nil {
			return err
		}
	} else {
		f.view.Minimized = true
	}

	return h.setMode(p, 0)
}

func (h *services) expandForm(p gamecore.Provider, f *sdkForm) error {
	f.view.Minimized = false

	if f.notice != nil {
		f.notice.started = GameMilliseconds()
	}
	if f.call != nil {
		return h.focusForm(p, f)
	}
	return nil
}

func AdvanceFormPresentation(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if len(h.forms) == 0 {
		return nil
	}
	return h.advanceForms(p, GameMilliseconds())
}

func (h *services) advanceForms(p gamecore.Provider, now uint32) error {
	if err := h.expireNotices(p, now); err != nil {
		return err
	}
	if len(h.forms) == 0 || !h.queuedPopupReady() || !h.canShowForm() {
		return nil
	}
	for _, f := range h.forms {

		if !f.launched || (f.dying && f.notice == nil) || !f.view.Minimized || (f.view.State != 1 && f.view.State != 2) {
			continue
		}
		if !h.hud.force {
			minimize, err := minimizePopups(p)
			if err != nil || minimize {
				return err
			}
		}
		if err := h.expandForm(p, f); err != nil {
			return err
		}

		if f.dying && f.notice == nil && !f.launching {
			return h.dropForm(p, f)
		}
		return nil
	}
	return nil
}

func sdkEditValues(view gfc.PopupForm, changes map[int32]string) ([]C.x5_form_edit_v1, []C.x5_wide, error) {
	var rows []C.x5_form_edit_v1
	var text []C.x5_wide
	matched := 0
	for _, field := range view.Content {
		if field.Kind != "Edit" {
			continue
		}
		value, ok := changes[field.Group]
		if ok {
			matched++
		} else {
			value = field.Text
		}
		if !utf8.ValidString(value) || strings.IndexByte(value, 0) >= 0 || gfc.EditUnits(value) > int(field.MaxChars) {
			return nil, nil, fmt.Errorf("invalid SDK popup edit group %d", field.Group)
		}
		start := len(text)
		text = append(text, sdkUnits([]rune(value))...)
		rows = append(rows, C.x5_form_edit_v1{group: C.int32_t(field.Group), length: C.size_t(len(text) - start)})
	}
	if matched != len(changes) {
		return nil, nil, gfc.ErrRetiredScreenInput
	}
	return rows, text, nil
}

func ReplyForm(p gamecore.Provider, event gfc.FormInput) ([]gfc.PopupForm, error) {
	h, e := presentationFormOwner(p)
	if e != nil {
		return nil, e
	}
	for _, f := range h.forms {
		if f.view.Serial != event.Serial || f.dying || !f.launched {
			continue
		}
		if f.view.Minimized != event.Expand {
			return nil, gfc.ErrRetiredScreenInput
		}
		if event.Cancel {
			if !f.view.CancelOnEscape || event.Expand || event.Index != -1 || event.CloseFromEdit != nil {
				return nil, gfc.ErrRetiredScreenInput
			}

			f.dying = true
		} else if event.Expand {
			if e = h.expandForm(p, f); e != nil {
				return nil, e
			}
		} else {
			var row gfc.PopupButton
			if event.CloseFromEdit != nil {
				if _, ok := f.view.CloseEdit(*event.CloseFromEdit); !ok || (f.reply == nil && f.call == nil) {
					return nil, gfc.ErrRetiredScreenInput
				}
				row.ID = -1
			} else {
				if event.Index < 0 || event.Index >= len(f.view.Buttons) {
					return nil, gfc.ErrRetiredScreenInput
				}
				row = f.view.Buttons[event.Index]
				if !row.Selectable() {
					return nil, gfc.ErrRetiredScreenInput
				}
			}
			var edits []C.x5_form_edit_v1
			var checks []C.x5_form_check_v1
			var text []C.x5_wide
			if f.call != nil {
				values, err := f.view.ChoiceReturns(event.Choices)
				if err != nil {
					return nil, err
				}
				for _, v := range values {
					if v.Kind != "CheckBoxes" {
						return nil, fmt.Errorf("unsupported SDK popup choice %s", v.Kind)
					}
					checks = append(checks, C.x5_form_check_v1{group: C.int32_t(v.Group), bits: C.int32_t(v.Value)})
				}
				edits, text, e = sdkEditValues(f.view, event.Edits)
				if e != nil {
					return nil, e
				}
			}

			if event.CloseFromEdit == nil && !row.Default && (f.reply == nil || row.Action != (gfc.WidgetAction{})) {

				if e = h.requirePostMenu(); e != nil {
					return nil, e
				}
				if _, _, e = ExecuteWidget(p, row.Action.Type, row.Action.Data1, row.Action.Data2, row.Option); e != nil {
					return nil, e
				}
			}

			if event.CloseFromEdit == nil && !row.Default && !row.Option {
				if e = h.playScreenSound("AS2D_IF_SCREENSELECT"); e != nil {
					return nil, e
				}
			}
			f.dying = true
			switch {
			case f.notice != nil:

			case f.reply != nil:
				if e = f.reply(row.ID, event); e != nil {
					return nil, e
				}
				if e = h.dropForm(p, f); e != nil {
					return nil, e
				}
				return h.formViews(), Check(p)
			default:
				var fail C.x5_failure
				if C.x5_form_reply_v3(p.Handle, p.Base, f.call, C.int32_t(row.ID),
					unsafe.SliceData(edits), C.size_t(len(edits)), (*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(text))), C.size_t(len(text)),
					unsafe.SliceData(checks), C.size_t(len(checks)), &fail) == 0 {
					return nil, errors.New(C.GoString(&fail.text[0]))
				}
			}
			if e = Check(p); e != nil {
				return nil, e
			}
		}
		if f.dying {
			if e = h.dropForm(p, f); e != nil {
				return nil, e
			}
		}
		return h.formViews(), nil
	}
	return nil, gfc.ErrRetiredScreenInput
}

//export x5_form_info
func x5_form_info(token C.uintptr_t, index C.size_t) unsafe.Pointer {
	h := mapOwner(token)
	if h == nil {
		return nil
	}
	var n C.size_t
	for _, f := range h.forms {
		if f.call == nil || !f.launched || f.dying {
			continue
		}
		if n == index {
			return f.call.info
		}
		n++
	}
	return nil
}

//export x5_form_write
func x5_form_write(token C.uintptr_t, ptr unsafe.Pointer, field *C.x5_form_field) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	for _, f := range h.forms {
		if unsafe.Pointer(f.call) == ptr {
			n, e := h.writeField(f, field)
			if e != nil {
				h.fail(e)
			}
			return C.int(n)
		}
	}
	h.fail(fmt.Errorf("SDK popup callback %d refers to a retired form", field.op))
	return 0
}
func (h *services) writeField(f *sdkForm, x *C.x5_form_field) (int, error) {
	v := &f.view
	wide := func(raw *C.x5_wide, n C.size_t) (string, error) {
		if raw == nil && n == 0 {
			return "", nil
		}
		return wideText(raw, n)
	}
	narrow := func(raw *C.char) (string, error) {
		if raw == nil {
			return "", nil
		}
		return h.codePage.Decode([]byte(C.GoString(raw)))
	}
	switch x.op {
	case C.X5_FORM_DYING:
		if f.dying {
			return 1, nil
		}
		return 0, nil
	case C.X5_FORM_CANCEL:
		f.dying = true
		return 0, nil
	}
	if f.launched {
		return 0, errors.New("mutating a sealed native popup")
	}
	var e error
	switch x.op {
	case C.X5_FORM_CHECKS:
		e = v.AddCheckBoxes(int32(x.id), int32(x.data1), int32(x.widget), int32(x.layout))
	case C.X5_FORM_CHECK_TEXT:
		var text, help string
		text, e = wide(x.text, x.count)
		if e == nil {
			help, e = wide(x.help, x.help_count)
		}
		if e == nil {
			e = v.SetCheckBoxText(int32(x.id), int32(x.data1), text, help)
		}
	case C.X5_FORM_CHECK_STATE:
		e = v.SetCheckBoxState(int32(x.id), int32(x.data1), x.option != 0)
	case C.X5_FORM_EDIT:
		if x.id < 0 || x.data1 < 0 || x.data2 < 0 {
			return 0, errors.New("invalid SDK edit group or size")
		}
		row := gfc.PopupElement{Kind: "Edit", Group: int32(x.id), PreferredChars: int32(x.data1), MaxChars: int32(x.data2)}
		row.Text, e = wide(x.text, x.count)
		if e == nil {
			row.Help, e = wide(x.help, x.help_count)
		}
		if e == nil {
			for _, el := range v.Content {
				if el.Kind == "Edit" && el.Group == row.Group {
					return 0, fmt.Errorf("duplicate SDK edit group %d", row.Group)
				}
			}
			v.Content = append(v.Content, row)
		}
	case C.X5_FORM_HEADER:
		v.Header, e = wide(x.text, x.count)
		v.HeaderAlign = int32(x.flags)
		v.HeaderSet = e == nil
	case C.X5_FORM_BODY:
		row := gfc.PopupElement{Kind: "Body", Align: int32(x.flags)}
		row.Text, e = wide(x.text, x.count)
		if e == nil {
			row.Help, e = wide(x.help, x.help_count)
		}
		if e == nil {
			row.Name, e = narrow(x.name)
		}
		if e == nil {
			v.Content = append(v.Content, row)
		}
	case C.X5_FORM_SEPARATOR:
		v.Content = append(v.Content, gfc.PopupElement{Kind: "Separator", Height: int32(x.id)})
	case C.X5_FORM_IMAGE:
		row := gfc.PopupElement{Kind: "Image", Width: int32(x.data1), Height: int32(x.data2)}
		row.Art, e = narrow(x.art)
		if e == nil {
			row.Help, e = wide(x.help, x.help_count)
		}
		if e == nil {
			v.Content = append(v.Content, row)
		}
	case C.X5_FORM_STYLE:
		var name string
		name, e = narrow(x.name)
		if e == nil {
			v.SetWindowStyle(name)
		}
	case C.X5_FORM_TYPE:
		v.Event = int32(x.id)
		v.Icon, e = narrow(x.name)
	case C.X5_FORM_BUTTON:
		label, e := wide(x.text, x.count)
		if e != nil {
			return 0, e
		}
		icon, e := narrow(x.art)
		if e != nil {
			return 0, e
		}
		v.AddButton(gfc.PopupButton{Text: label, Icon: icon, ID: int32(x.id), Layout: int32(x.layout), Justify: int32(x.flags), Action: gfc.WidgetAction{Type: int32(x.widget), Data1: int32(x.data1), Data2: int32(x.data2)}, Option: x.option != 0})
	case C.X5_FORM_LAUNCH:
		v.State = int32(x.id)
		v.Scroll = int32(x.flags)
		if x.option != 0 {
			ok, e := h.defaultOK()
			if e != nil {
				return 0, e
			}
			v.AddButton(ok)
		}
		e = h.launchFormView(activeClient.Load().provider, f)
	default:
		return 0, fmt.Errorf("unhandled original popup field %d", x.op)
	}
	return 0, e
}
