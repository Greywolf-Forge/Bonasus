//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "graph_sources.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/presentation"
	"errors"
	"unsafe"
)

func MainMenuScene(p gamecore.Provider, index int32) (string, error) {
	return mainMenuGraphic(p, index, C.X5_MENU_SCENE)
}

func LoadBackground(p gamecore.Provider, index int32) (string, error) {
	return mainMenuGraphic(p, index, C.X5_MENU_LOADING)
}

func ConfiguredLoadBackground(p gamecore.Provider, index int32, allowSlideshow bool) (string, error) {
	if allowSlideshow {
		return mainMenuGraphic(p, index, C.X5_MENU_NEW_LOADING)
	}
	return LoadBackground(p, index)
}

func mainMenuGraphic(p gamecore.Provider, index int32, graphic C.int) (string, error) {
	name, _, err := readMenuGraphic(p, index, graphic)
	return name, err
}

func readMenuGraphic(p gamecore.Provider, index int32, graphic C.int) (string, bool, error) {
	h, e := preMenuOwner(p)
	if e != nil {
		return "", false, e
	}
	var path *C.char
	var show C.int
	var f C.x5_failure
	if C.x5_main_menu_graphic(p.Handle, p.Base, C.int32_t(index), graphic, &path, &show, &f) == 0 {
		return "", false, errors.New(C.GoString(&f.text[0]))
	}
	name, e := h.codePage.Decode([]byte(C.GoString(path)))
	return name, show != 0, errors.Join(e, Check(p))
}

func LoadingPresentation(p gamecore.Provider, index int32, allow bool) (string, []presentation.LoadingSlide, error) {
	kind := C.int(C.X5_MENU_LOADING)
	if allow {
		kind = C.X5_MENU_NEW_LOADING
	}
	path, show, err := readMenuGraphic(p, index, kind)
	if err != nil || !show {
		return path, nil, err
	}
	var count C.int32_t
	var f C.x5_failure
	if C.x5_slide_count(p.Handle, p.Base, &count, &f) == 0 {
		return "", nil, errors.New(C.GoString(&f.text[0]))
	}
	if count < 0 {
		return "", nil, errors.New("negative SDK slideshow size")
	}
	rows := make([]presentation.LoadingSlide, 0, int(count))
	h, err := preMenuOwner(p)
	if err != nil {
		return "", nil, err
	}
	for i := range count {
		var file, transition *C.char
		var start C.float
		if C.x5_slide_row(p.Handle, p.Base, i, &file, &transition, &start, &f) == 0 {
			return "", nil, errors.New(C.GoString(&f.text[0]))
		}
		name, e := h.codePage.Decode([]byte(C.GoString(file)))
		if e != nil {
			return "", nil, e
		}
		rows = append(rows, presentation.LoadingSlide{Path: name, Start: float32(start), Transition: C.GoString(transition)})
	}
	return path, rows, Check(p)
}

func mainMenuSoundtrack(p gamecore.Provider, index int32) (string, error) {
	h, e := preMenuOwner(p)
	if e != nil {
		return "", e
	}
	var name *C.char
	var f C.x5_failure
	if C.x5_main_menu_sound(p.Handle, p.Base, C.int32_t(index), &name, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(name))
	tag, e := h.codePage.Decode([]byte(C.GoString(name)))
	return tag, errors.Join(e, Check(p))
}

func GraphSources(p gamecore.Provider) (string, int32, int32, error) {

	h, e := preMenuOwner(p)
	if e != nil {
		return "", 0, 0, e
	}
	var path *C.char
	var white, black C.int32_t
	var f C.x5_failure
	if C.x5_graph_sources(p.Handle, p.Base, &path, &white, &black, &f) == 0 {
		return "", 0, 0, errors.New(C.GoString(&f.text[0]))
	}
	asset, e := h.codePage.Decode([]byte(C.GoString(path)))
	return asset, int32(white), int32(black), errors.Join(e, Check(p))
}

func InterfaceGraphic(p gamecore.Provider, tag string) (string, error) {
	h, e := preMenuOwner(p)
	if e != nil {
		return "", e
	}
	c := C.CString(tag)
	defer C.free(unsafe.Pointer(c))
	var path *C.char
	var f C.x5_failure
	if C.x5_interface_graphic(p.Handle, p.Base, c, &path, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	name, e := h.codePage.Decode([]byte(C.GoString(path)))
	return name, errors.Join(e, Check(p))
}

func LoadingHints(p gamecore.Provider, text *gametext.Catalog) ([]string, error) {
	if _, err := preMenuOwner(p); err != nil {
		return nil, err
	}
	var count C.int32_t
	var f C.x5_failure
	if C.x5_loading_hint_count(p.Handle, p.Base, &count, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}

	if count <= 0 || count > 65535 {
		return nil, errors.New("SDK Hint count outside CvRandom range")
	}
	hints := make([]string, count)
	for i := range hints {
		var ptr *C.x5_wide
		var units C.size_t
		if C.x5_loading_hint_key(p.Handle, p.Base, C.int32_t(i), &ptr, &units, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		key, err := wideText(ptr, units)
		if err != nil {
			return nil, err
		}
		hints[i], err = text.Plain(key)
		if err != nil {
			return nil, err
		}
	}
	return hints, Check(p)
}

func randomSlidePaths(p gamecore.Provider, h *services) ([]string, error) {
	var count C.int32_t
	var f C.x5_failure
	if C.x5_random_slide_count(p.Handle, p.Base, &count, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if count <= 0 {
		return nil, errors.New("SDK has no random slides")
	}
	paths := make([]string, int(count))
	for i := range count {
		var file *C.char
		if C.x5_random_slide_path(p.Handle, p.Base, i, &file, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		path, err := h.codePage.Decode([]byte(C.GoString(file)))
		if err != nil {
			return nil, err
		}
		paths[i] = path
	}
	return paths, nil
}
