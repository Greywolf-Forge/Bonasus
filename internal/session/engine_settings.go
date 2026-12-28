//go:build bts319 && linux && amd64 && cgo

package session

// #include "players.h"
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func EngineSettings(p gamecore.Provider) (*presentation.EngineSettings, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	return &activeClient.Load().host.engineSettings, nil
}

//export x5_engine_setting
func x5_engine_setting(token C.uintptr_t, name, value *C.char) C.int {
	h := mapOwner(token)
	if h == nil || name == nil || value == nil || *name == 0 {
		return 0
	}
	key, text := C.GoString(name), C.GoString(value)

	if key == "KeepTurnLogPlacement" && strings.HasPrefix(text, assets.PersonalPrefix) {
		if log := h.hud.log; log != nil {
			file, err := h.codePage.Decode([]byte(text))
			if err == nil {
				err = log.syncPlacement(h.catalog, file, h.windowSize)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "turn log placement %q: %v\n", text, err)
			}
		}
		return 1
	}
	if !h.engineSettings.Set(key, text) {
		return 1
	}
	if key == "BridgeArtKeys" && !h.plots.bridges.dirty {
		h.plots.bridges.dirty = true
		h.entities.visualRevision++
	}
	if !presentation.EngineSettingUsed(key, text) {
		fmt.Fprintf(os.Stderr, "engine setting %s=%q has no effect yet\n", key, text)
	}
	return 1
}

func SetWindowSize(p gamecore.Provider, width, height int) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.windowSize = presentation.Mode{Width: width, Height: height}
	return nil
}

//export x5_window_size
func x5_window_size(token C.uintptr_t, width, height *C.int) C.int {
	h := mapOwner(token)
	if h == nil || h.windowSize.Width < 1 || h.windowSize.Height < 1 {
		return 0
	}
	*width, *height = C.int(h.windowSize.Width), C.int(h.windowSize.Height)
	return 1
}

//export x5_open_game_file
func x5_open_game_file(token C.uintptr_t, name *C.char) C.intptr_t {
	h := mapOwner(token)
	if h == nil || name == nil {
		return -1
	}
	text, err := h.codePage.Decode([]byte(C.GoString(name)))
	if err != nil {
		h.fail(err)
		return -1
	}
	file, err := h.catalog.GameFile(text)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "mod file %q: %v\n", text, err)
		}
		return -1
	}
	defer file.Close()
	fd, err := platform.DuplicateFile(file)
	if err != nil {
		h.fail(err)
		return -1
	}
	return C.intptr_t(fd)
}

//export x5_close_game_handle
func x5_close_game_handle(value C.intptr_t) { platform.CloseDuplicate(uintptr(value)) }
