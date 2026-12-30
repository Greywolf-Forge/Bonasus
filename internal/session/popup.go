//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "popup.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func CloseScreenWidgetType() int32 { return int32(C.x5_close_screen_widget_type_v1()) }

var ErrNativePopup = errors.New("queued native popup requires its form receiver")

func OpenNextScreen(p gamecore.Provider) (row *PendingPopup, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if h.python == nil || (h.mapScript == nil || !h.mapScript.gameStartReported) && !h.coldUpdateReady() {
		return nil, errors.New("opening a screen requires a started SDK world and Python")
	}
	if !h.queuedPopupReady() {
		return nil, nil
	}
	h.launchingQueued = true
	defer func() { h.launchingQueued = false }()
	var item C.x5_popup_call
	var fail C.x5_failure
	if C.x5_take_screen_v1(p.Handle, p.Base, 0, &item, &fail) == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if item.kind < 0 {
		return nil, nil
	}
	if item.info != nil {
		defer func() {
			if C.x5_release_screen_v1(p.Handle, p.Base, &item, &fail) == 0 {
				err = errors.Join(err, errors.New(C.GoString(&fail.text[0])))
			}
		}()
		name, e := wideText(item.text, item.size)
		if e != nil {
			return nil, e
		}
		row = &PendingPopup{Player: int(item.owner), Type: int(item.kind), Text: name}

		called := false
		previous := h.python.call
		h.python.call = func(module, method string, args unsafe.Pointer, kind CallbackKind) (PythonResult, error) {
			result, e := previous(module, method, args, kind)
			if module == "CvScreensInterface" && method == name && (kind == VoidCall || kind == ScalarCall) &&
				e == nil && result.Called && !result.Raised {
				called = true
			}
			return result, e
		}
		defer func() { h.python.call = previous }()
		h.usedButtonPopup = true
		unshown := &sdkForm{call: &item, launching: true}
		h.forms = append(h.forms, unshown)
		defer func() {
			if i := slices.Index(h.forms, unshown); i >= 0 {
				h.forms = slices.Delete(h.forms, i, i+1)
			}
		}()
		if e := h.popupCreated(); e != nil {
			return row, e
		}
		if C.x5_launch_screen_v1(p.Handle, p.Base, &item, &fail) == 0 {
			return row, errors.New(C.GoString(&fail.text[0]))
		}
		if e := Check(p); e != nil {
			return row, e
		}
		if !called {
			return row, fmt.Errorf("SDK did not dispatch CvScreensInterface.%s", name)
		}
		return row, h.markPopupProcessed(p, &item)
	}
	return nil, fmt.Errorf("%w (type %d)", ErrNativePopup, int(item.kind))
}

func (h *services) markPopupProcessed(p gamecore.Provider, item *C.x5_popup_call) error {
	var player, sender C.int32_t
	var f C.x5_failure
	if C.x5_popup_processed_v1(p.Handle, p.Base, item, &player, &sender, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	h.transport.enqueue(localMessage{processedPlayer: int32(player), sender: int32(sender)})
	return nil
}

func (h *services) closePopupDispatcher(p gamecore.Provider) error {
	if e := h.closeForms(p); e != nil {
		return e
	}
	var f C.x5_failure
	if h.usedWidgetData {
		if C.x5_close_widget_dispatcher_v1(p.Handle, p.Base, &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		h.usedWidgetData = false
	}
	if !h.usedButtonPopup {
		return nil
	}
	if C.x5_close_popup_dispatcher_v1(p.Handle, p.Base, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	h.usedButtonPopup = false
	return nil
}

func ExecuteWidget(p gamecore.Provider, kind, a, b int32, option bool) (handled, close bool, err error) {
	return ExecuteWidgetContact(p, kind, a, b, option, false)
}

func ExecuteWidgetContact(p gamecore.Provider, kind, a, b int32, option, alternate bool) (handled, close bool, err error) {

	h, err := preMenuOwner(p)
	if err != nil {
		return false, false, err
	}
	h.usedWidgetData = true
	var hit, exits C.int
	var f C.x5_failure
	if C.x5_widget_action_v2(p.Handle, p.Base, C.int(kind), C.int(a), C.int(b), C.int(truth(option)), C.int(truth(alternate)), &hit, &exits, &f) == 0 {
		return false, false, errors.New(C.GoString(&f.text[0]))
	}
	handled, close = hit != 0, exits != 0
	if err = Check(p); err != nil {
		return handled, close, err
	}
	if !alternate && (kind == widgetGlobeLayer || kind == widgetGlobeOption) {
		return true, close, h.globeWidget(p, kind, a)
	}
	if !alternate && kind >= firstBuilderWidget && kind < firstBuilderWidget+int32(len(builderWidgetCalls)) {
		err = h.callBuilder(p, builderWidgetCalls[kind-firstBuilderWidget])
	}
	return handled, close, err
}

func SoundSelectionState(p gamecore.Provider) (*bool, error) {
	h, e := postMenuOwner(p)
	if e != nil || h.selectionReady == nil {
		return nil, e
	}
	v := *h.selectionReady
	return &v, nil
}

func BindMappedClient(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.mappedClient = true
	return nil
}
