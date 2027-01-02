//go:build bts319 && linux && amd64 && cgo

package session

import (
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type appNotice struct {
	started, timeout uint32
}

func (h *services) showNotice(p gamecore.Provider, header string, timeout uint32) error {
	return h.launchNotice(p, gfc.PopupForm{State: 1, Header: header, HeaderAlign: 1}, timeout)
}

func ShowPeaceTradeError(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	body, err := h.translations.Plain("TXT_KEY_PEACE_ERROR")
	if err != nil {
		return err
	}
	return h.launchNotice(p, gfc.PopupForm{
		State: 0, Content: []gfc.PopupElement{{Kind: "Body", Text: body, Align: 4}},
	}, 0)
}

func (h *services) launchNotice(p gamecore.Provider, view gfc.PopupForm, timeout uint32) error {
	view.Serial, view.SDKBuilt = h.nextForm+1, true
	ok, err := h.defaultOK()
	if err != nil {
		return err
	}
	form := &sdkForm{view: view, notice: &appNotice{timeout: timeout}}
	form.view.AddButton(ok)
	return h.launchAppForm(p, form)
}

func (f *sdkForm) checkNoticeTimeout(now uint32) {
	if n := f.notice; n != nil && f.launched && n.timeout != 0 && now-n.started > n.timeout {
		f.dying = true
	}
}

func (h *services) expireNotices(p gamecore.Provider, now uint32) error {
	for i := 0; i < len(h.forms); {
		f := h.forms[i]

		f.checkNoticeTimeout(now)

		if f.notice == nil || !f.dying || f.view.Minimized {
			i++
			continue
		}
		if err := h.dropForm(p, f); err != nil {
			return err
		}
	}
	return nil
}

func (h *services) toggleAutoSave(p gamecore.Provider, interval int32) error {
	h.autoSaveDisabled = !h.autoSaveDisabled && interval != 0
	header := "AutoSave Disabled"
	if !h.autoSaveDisabled && interval != 0 {
		header = fmt.Sprintf("AutoSave Enabled, interval=%d", interval)
	}
	return h.showNotice(p, header, 1000)
}
