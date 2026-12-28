//go:build bts319 && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "engine.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"bonasusx5/internal/gamecore"
)

type GameFiles struct {
	Save        func(string) error
	CaptureJPEG func(string) error
}

func WithGameFiles(p gamecore.Provider, files GameFiles, run func() error) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if files.Save == nil || run == nil || h.gameFiles != nil {
		return errors.New("invalid or already bound game file service")
	}
	h.gameFiles = &files
	defer func() { h.gameFiles = nil }()
	return run()
}

func (h *services) gameFilename(raw *C.char, length C.size_t) (string, error) {
	if raw == nil || length == 0 || length > math.MaxInt32 {
		return "", errors.New("invalid SDK filename length")
	}
	name := C.GoStringN(raw, C.int(length))
	if strings.ContainsAny(name, "\x00\r\n") {
		return "", errors.New("invalid SDK filename")
	}

	if !utf8.ValidString(name) {
		return h.codePage.Decode([]byte(name))
	}
	return name, nil
}

//export x5_engine_save_as_v1
func x5_engine_save_as_v1(token C.uintptr_t, raw *C.char, length C.size_t, kind C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if h.gameFiles == nil || h.saving || h.shuttingDown || kind != normalSaveSlot {
		h.fail(fmt.Errorf("unavailable or recursive engine SaveGame (slot %d)", kind))
		return 0
	}
	h.saving = true
	defer func() { h.saving = false }()
	path, err := h.gameFilename(raw, length)
	if err == nil {
		err = h.gameFiles.Save(path)
	}
	if err != nil {
		h.fail(fmt.Errorf("engine SaveGame %q: %w", path, err))
		return 0
	}
	return 1
}
