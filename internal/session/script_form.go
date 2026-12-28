//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

func (h *services) defaultOK() (gfc.PopupButton, error) {
	s, e := h.translations.Plain("TXT_KEY_MAIN_MENU_OK")
	return gfc.PopupButton{Text: s, ID: -1, Default: true}, e
}
func PythonPopupOK(p gamecore.Provider) (gfc.PopupButton, error) {
	h, e := preMenuOwner(p)
	if e != nil {
		return gfc.PopupButton{}, e
	}
	return h.defaultOK()
}

func BeginPythonForm(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	return activeClient.Load().host.popupCreated()
}

func OpenPythonForm(p gamecore.Provider, form gfc.PopupForm, noEventContext bool, reply func(int32, gfc.FormInput) error, release func()) error {
	h, e := preMenuOwner(p)
	if e != nil {
		return e
	}
	menuImmediate := noEventContext && form.State == 0
	if !h.postMenu && (!h.unitFrame.menuActive || !menuImmediate) {
		return h.requirePostMenu()
	}
	if h.python == nil || reply == nil || release == nil || form.Serial != 0 || h.nextForm == math.MaxUint64 {
		return errors.New("invalid Python popup lifetime")
	}
	h.nextForm++
	form.Serial = h.nextForm
	f := &sdkForm{view: form.Clone(), reply: reply, release: release, menuImmediate: menuImmediate}
	if e := h.launchFormView(p, f); e != nil {
		return e
	}
	h.forms = append(h.forms, f)
	return nil
}

func (h *services) releaseScriptForms() {
	h.forms = slices.DeleteFunc(h.forms, func(f *sdkForm) bool {

		if f.release == nil || f.call != nil || f.sign != nil {
			return false
		}
		f.release()
		f.release = nil
		return true
	})
}

func presentationFormOwner(p gamecore.Provider) (*services, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if h.postMenu {
		return h, nil
	}
	if !h.unitFrame.menuActive {
		return nil, h.requirePostMenu()
	}
	for _, f := range h.forms {
		if !f.menuImmediate || f.call != nil || f.view.State != 0 || f.reply == nil || f.release == nil {
			return nil, errors.New("pre-menu form lost its immediate Python context")
		}
	}
	return h, nil
}

func PresentedForms(p gamecore.Provider) ([]gfc.PopupForm, error) {
	h, e := presentationFormOwner(p)
	if e != nil {
		return nil, e
	}
	return h.formViews(), nil
}
