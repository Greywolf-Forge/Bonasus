//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "text.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func ApplicationRawText(p gamecore.Provider, input []uint16) ([]uint16, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	h := activeClient.Load().host
	if h.translations == nil {
		return nil, errors.New("native translator has no completed session catalog")
	}
	return h.translations.NativeRawNoArgs(input, func(value []uint16) ([]uint16, error) { return h.finishRawText(p, value) })
}

func (h *services) finishRawText(p gamecore.Provider, value []uint16) ([]uint16, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	var enabled C.int32_t
	var failure C.x5_failure
	if C.x5_text_finish_enabled_v1(p.Handle, p.Base, &enabled, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return nil, err
	}
	if enabled == 0 {
		return value, nil
	}
	py := h.python
	if py == nil || py.wideArgs == nil {
		return nil, errors.New("enabled finishText has no actual interpreter argument owner")
	}
	args, release, err := py.wideArgs(value)
	if err != nil {
		return nil, err
	}
	if args == nil || release == nil {
		return nil, errors.New("finishText argument owner returned no retained tuple")
	}
	defer release()
	result, err := py.call("CvTranslator", "finishText", args, RawWideCall)
	py.lastDefault = result.Default

	if hostErr := Check(p); hostErr != nil && !errors.Is(err, hostErr) {
		err = errors.Join(err, hostErr)
	}
	if err != nil {
		return nil, err
	}
	if !result.Called || !result.Written {
		return value, nil
	}
	out := make([]uint16, len(result.Values))
	for i, v := range result.Values {
		if v < 0 || v > 0xffff {
			return nil, errors.New("raw Python result exceeds one WORD")
		}
		out[i] = uint16(v)
	}
	return out, nil
}
