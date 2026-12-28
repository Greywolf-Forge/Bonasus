//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include <wchar.h>
#include "../session/bridge.h"
int x5_diplomacy_has_religion(void*,void*,int,int*,x5_failure*);
int x5_annual_trade(void*,void*,int,int*,x5_failure*);
int x5_diplomacy_word(void*,void*,const char*,int,int,wchar_t**,x5_failure*);
*/
import "C"

import (
	"bonasusx5/internal/session"
	"errors"
	"strings"
	"unsafe"
)

func (r *Runtime) diplomacyWord(field string, form int) (string, bool, error) {
	var our C.int
	if strings.HasPrefix(field, "[OUR_") {
		our = 1
	}
	var text *C.wchar_t
	var f C.x5_failure
	key := C.CString(field)
	defer C.free(unsafe.Pointer(key))
	p := r.provider

	if field == "[OUR_STATE_RELIGION" || field == "[CT_STATE_RELIGION" {
		id := r.diplomacy.Request.Active
		if our != 0 {
			id = r.diplomacy.Request.Who
		}
		var has C.int
		if C.x5_diplomacy_has_religion(p.Handle, p.Base, C.int(id), &has, &f) == 0 {
			return "", false, errors.Join(errors.New(C.GoString(&f.text[0])), session.Check(p))
		}
		if err := session.Check(p); err != nil {
			return "", false, err
		}
		if has == 0 {
			value, err := r.textCatalog.PythonText("TXT_KEY_MISC_NO_STATE_RELIGION", nil)
			return value, true, err
		}
	}
	ok := C.x5_diplomacy_word(p.Handle, p.Base, key, C.int(form), our, &text, &f)
	if text != nil {
		defer C.free(unsafe.Pointer(text))
	}
	if ok == 0 {
		return "", false, errors.Join(errors.New(C.GoString(&f.text[0])), session.Check(p))
	}
	if err := session.Check(p); err != nil || text == nil {
		return "", false, err
	}
	return string(unsafe.Slice((*rune)(unsafe.Pointer(text)), int(C.wcslen(text)))), true, nil
}

func (r *Runtime) annualTrade(item int) (bool, error) {
	var annual C.int
	var f C.x5_failure
	p := r.provider
	if C.x5_annual_trade(p.Handle, p.Base, C.int(item), &annual, &f) == 0 {
		return false, errors.Join(errors.New(C.GoString(&f.text[0])), session.Check(p))
	}
	return annual != 0, session.Check(p)
}
