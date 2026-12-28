//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "font.h"
*/
import "C"
import (
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
)

func MaxFontSymbols(p gamecore.Provider) (int32, error) {
	if err := Check(p); err != nil {
		return 0, err
	}
	var count C.int
	var f C.x5_failure
	ok := C.x5_max_font_symbols_v1(p.Handle, p.Base, &count, &f)
	err := Check(p)
	if ok == 0 {
		return 0, errors.Join(errors.New(C.GoString(&f.text[0])), err)
	}
	return int32(count), err
}

func InfoColor(p gamecore.Provider, id int32) (out [4]float32, err error) {
	if _, e := preMenuOwner(p); e != nil {
		return out, e
	}
	var f C.x5_failure
	var v [4]C.float
	if C.x5_info_color_v1(p.Handle, p.Base, C.int(id), &v[0], &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	for i, c := range v {
		out[i] = float32(c)
	}
	return out, Check(p)
}

type fontState struct {
	rendererSource gfc.FFontRendererSource
	application    *applicationFonts
	groups         []gametext.FontGroup
	banks          map[bitmapBankKey]*gametext.BitmapBank
	letters        *gametext.BitmapFont
	assigning      bool
	ids            gametext.FontSymbols
}

func (h *services) initFontTags(p gamecore.Provider) error {
	if h.font.ids != nil || h.translations == nil {
		return errors.New("invalid GameFont initialization order")
	}
	h.font.ids = make(gametext.FontSymbols)
	if h.graphicsAssets != nil {
		if err := h.initApplicationFonts(p); err != nil {
			return err
		}
	} else {
		h.font.assigning = true
		err := h.assignFontIDs(p, 0x2123, 25)
		h.font.assigning = false
		if err != nil {
			return err
		}
	}
	if h.err != nil {
		return h.err
	}
	handle := cgo.NewHandle(h)
	defer handle.Delete()
	var f C.x5_failure
	if C.x5_translator_tags_v1(p.Handle, p.Base, C.uintptr_t(handle), &f) == 0 {
		return errors.Join(errors.New(C.GoString(&f.text[0])), h.err)
	}
	return h.err
}

func (h *services) assignFontIDs(p gamecore.Provider, first, padding int32) error {
	if err := Check(p); err != nil {
		return err
	}
	var f C.x5_failure
	ok := C.x5_assign_fonts_v1(p.Handle, p.Base, C.int(first), C.int(padding), &f)
	err := Check(p)
	if ok == 0 {
		return errors.Join(errors.New(C.GoString(&f.text[0])), err)
	}
	return err
}

//export x5_font_symbol
func x5_font_symbol(token C.uintptr_t, index, write, value C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	if h.font.application != nil {
		client := activeClient.Load()
		if client == nil || client.host != h {
			h.fail(errors.New("SDK GameFont callback outside current application"))
			return -1
		}
		source := applicationFontSource{h, client.provider}
		if write != 0 {
			if err := gfc.WriteFFontSymbol(source, int32(index), int32(value)); err != nil {
				h.fail(err)
				return -1
			}

			h.font.ids[int(index)] = int(value)
			return value
		}
		v, err := gfc.ReadFFontSymbol(source, int32(index))
		if err != nil {
			h.fail(err)
			return -1
		}
		return C.int(v)
	}
	if write != 0 {
		if !h.font.assigning || index < 0 {
			h.fail(errors.New("invalid SDK GameFont assignment"))
			return -1
		}
		h.font.ids[int(index)] = int(value)
		return value
	}
	if h.font.ids == nil {
		h.fail(errors.New("GameFont table has not been initialized"))
		return -1
	}
	return C.int(h.font.ids.ID(int(index)))
}

//export x5_store_tags
func x5_store_tags(token C.uintptr_t, data *C.x5_font_tag, n C.size_t, links C.x5_font_links) C.int {
	h := mapOwner(token)
	if h == nil || h.err != nil {
		return 0
	}
	out := make(map[string]string, int(n))
	for _, row := range unsafe.Slice(data, int(n)) {
		k, e := wideText(row.key, row.key_size)
		if e != nil {
			h.fail(e)
			return 0
		}
		v, e := wideText(row.value, row.value_size)
		if e != nil {
			h.fail(e)
			return 0
		}
		out[k] = v
	}
	read := func(v C.x5_font_text) string {
		s, err := wideText(v.data, v.size)
		if err != nil {
			h.fail(err)
		}
		return s
	}
	tags := gametext.LinkTags{Open: read(links.opening), Close: read(links.closing), Replacement: read(links.replacement)}
	if h.err != nil {
		return 0
	}
	if e := h.translations.BindSymbols(out, h.font.ids, tags); e != nil {
		h.fail(e)
		return 0
	}
	return 1
}
