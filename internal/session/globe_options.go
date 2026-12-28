//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "globe_options.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"

	"bonasusx5/internal/gamecore"
)

type globeOptionLabel struct {
	text string
	err  error
}

func GlobeOptionName(p gamecore.Provider, ordinal, option int) (string, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return "", err
	}
	layers := h.globeLayers
	if layers == nil || ordinal < 0 || ordinal >= len(layers.rows) {
		return "", errors.New("globe option name requires a registered layer")
	}
	row := layers.rows[ordinal]
	if option < 0 || option >= row.Options {
		return "", errors.New("option outside registered globe layer")
	}
	var label globeOptionLabel
	token := cgo.NewHandle(&label)
	defer token.Delete()
	var failure C.x5_failure
	if C.x5_globe_option_name_v1(p.Handle, p.Base, C.int(row.SDKType), C.int(option), C.uintptr_t(token), &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	return label.text, errors.Join(label.err, Check(p))
}

//export x5_globe_option_text
func x5_globe_option_text(token C.uintptr_t, text *C.x5_wide, n C.size_t) {
	label := cgo.Handle(token).Value().(*globeOptionLabel)
	label.text, label.err = wideText(text, n)
}
