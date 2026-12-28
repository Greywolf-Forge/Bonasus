//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "event_popup.h"
#include <stdlib.h>
*/
import "C"

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"strings"
	"unicode/utf8"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
)

//go:embed event_popup.py
var eventPopups string

//export x5_begin_python_form
func x5_begin_python_form(token C.uintptr_t, failure **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		err = session.BeginPythonForm(r.provider)
	}
	if err != nil {
		*failure = C.CString(err.Error())
		return 0
	}
	return 1
}

//export x5_open_python_form
func x5_open_python_form(token C.uintptr_t, source *C.char, defaultOK C.int, receiver unsafe.Pointer, failure **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if err := r.openEventPopup(C.GoString(source), defaultOK != 0, receiver); err != nil {
		*failure = C.CString(err.Error())
		return 0
	}
	return 1
}

func (r *Runtime) openEventPopup(source string, defaultOK bool, receiver unsafe.Pointer) error {
	if e := r.ready(); e != nil {
		return e
	}
	var request struct {
		gfc.PopupForm
		NoEventContext *bool
	}
	if e := json.Unmarshal([]byte(source), &request); e != nil {
		return e
	}
	if request.NoEventContext == nil {
		return errors.New("Python popup requires its event-context disposition")
	}
	form := request.PopupForm
	fields := make(map[int32]gfc.PopupElement)
	spins := make(map[int32]gfc.PopupElement)
	pulls := make(map[int32]gfc.PopupElement)
	for _, v := range form.Content {
		if v.Kind == "Edit" {

			if v.Group < 0 || v.Group == math.MaxInt32 {
				return errors.New("invalid SDK popup edit group")
			}
			fields[v.Group] = v
		}
		if v.Kind == "PullDown" {
			if v.Group < 0 || v.Group == math.MaxInt32 || v.PullDown == nil {
				return errors.New("invalid SDK popup PullDown group or items")
			}
			if v.PullDown.Selected < -1 || int64(v.PullDown.Selected) >= int64(len(v.PullDown.Items)) {
				return errors.New("invalid SDK popup PullDown selection")
			}
			pulls[v.Group] = v
		}
		if v.Kind == "SpinBox" {
			if v.Group < 0 || v.Group == math.MaxInt32 || v.Spin == nil {
				return errors.New("invalid SDK popup SpinBox index or value")
			}
			spins[v.Group] = v
		}
	}
	if defaultOK {
		button, e := session.PythonPopupOK(r.provider)
		if e != nil {
			return e
		}
		form.AddButton(button)
	}
	return session.OpenPythonForm(r.provider, form, *request.NoEventContext, func(id int32, answer gfc.FormInput) error {
		return r.uiCall(func() error { return r.replyEventPopup(receiver, id, form, fields, spins, pulls, answer) })
	}, func() { C.x5_release_python_form(receiver) })
}

func (r *Runtime) replyEventPopup(receiver unsafe.Pointer, button int32, form gfc.PopupForm, fields, spins, pulls map[int32]gfc.PopupElement, answer gfc.FormInput) error {
	if e := r.ready(); e != nil {
		return e
	}
	changes := answer.Edits
	for group := range changes {
		if _, found := fields[group]; !found {
			return fmt.Errorf("unknown popup edit group %d", group)
		}
	}
	values := make([]C.x5_edit_value, 0, len(fields))
	defer func() {
		for _, v := range values {
			C.free(unsafe.Pointer(v.text))
		}
	}()
	for group, field := range fields {
		text, edited := changes[group]
		if !edited {
			text = field.Text
		}
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return errors.New("invalid popup edit text")
		}
		if units := gfc.EditUnits(text); units > int(field.MaxChars) {
			return fmt.Errorf("popup edit group %d accepts %d UTF-16 units, received %d", group, field.MaxChars, units)
		}
		values = append(values, C.x5_edit_value{group: C.int32_t(group), text: C.CString(text)})
	}
	for group := range answer.Spins {
		if _, ok := spins[group]; !ok {
			return fmt.Errorf("unknown popup SpinBox index %d", group)
		}
	}
	spinValues := make([]C.x5_spin_value, 0, len(spins))
	for group, field := range spins {
		value, changed := answer.Spins[group]
		if !changed {
			value = field.Spin.ReturnValue()
		}
		spinValues = append(spinValues, C.x5_spin_value{group: C.int32_t(group), value: C.int32_t(value)})
	}
	for group := range answer.PullDowns {
		if _, ok := pulls[group]; !ok {
			return fmt.Errorf("unknown popup PullDown group %d", group)
		}
	}
	pullValues := make([]C.x5_pull_value, 0, len(pulls))
	for group, field := range pulls {
		value, changed := answer.PullDowns[group]
		if !changed {
			value = field.PullDown.ReturnValue()
		}
		if !field.PullDown.HasValue(value) {
			return fmt.Errorf("popup PullDown group %d has no value %d", group, value)
		}
		pullValues = append(pullValues, C.x5_pull_value{group: C.int32_t(group), value: C.int32_t(value)})
	}
	answers, err := form.ChoiceReturns(answer.Choices)
	if err != nil {
		return err
	}
	var radios, checks, lists []C.x5_pull_value
	for _, value := range answers {
		item := C.x5_pull_value{group: C.int32_t(value.Group), value: C.int32_t(value.Value)}
		switch value.Kind {
		case "RadioButtons":
			radios = append(radios, item)
		case "ListBox":
			lists = append(lists, item)
		case "CheckBoxes":
			checks = append(checks, item)
		}
	}
	var f C.x5_python_failure
	if C.x5_reply_python_form(receiver, C.int32_t(button), unsafe.SliceData(values), C.size_t(len(values)), unsafe.SliceData(spinValues), C.size_t(len(spinValues)), unsafe.SliceData(pullValues), C.size_t(len(pullValues)), unsafe.SliceData(radios), C.size_t(len(radios)), unsafe.SliceData(checks), C.size_t(len(checks)), unsafe.SliceData(lists), C.size_t(len(lists)), &f) == 0 {
		return errors.New(C.GoString(&f.message[0]))
	}
	return nil
}
