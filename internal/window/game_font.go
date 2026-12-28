//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"unsafe"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc/theme"
)

type CaptionAtlas struct {
	SHA     string
	Symbols int
}
type gameFontPair struct {
	source              *gametext.CaptionBanks
	small, large, plain *C.x5_font
	smallTag, largeTag  string
}

func (v *gameFontPair) close() {
	for _, f := range []*C.x5_font{v.small, v.large, v.plain} {
		if f != nil {
			C.x5_font_drop(f)
		}
	}
	*v = gameFontPair{}
}
func (w *Window) makeGameFont(source *gametext.BitmapBank, ascent, descent int, symbolsOnly bool) (*C.x5_font, CaptionAtlas, string, error) {
	var report CaptionAtlas
	if source == nil || source.Font == nil || source.Font.Atlas == nil {
		return nil, report, "", errors.New("missing SDK bitmap font")
	}
	font := source.Font
	img := font.Atlas
	bounds := img.Bounds()
	if img.Stride != bounds.Dx()*4 || bounds.Dx() > math.MaxInt32 || bounds.Dy() > math.MaxInt32 {
		return nil, report, "", errors.New("invalid SDK bitmap font image")
	}
	var cells []C.x5_font_cell
	report.SHA = source.SHA
	for code, g := range font.Glyphs {

		if symbolsOnly && !g.Symbol {
			continue
		}
		cells = append(cells, C.x5_font_cell{code: C.int32_t(code), x: C.int32_t(g.X), y: C.int32_t(g.Y), width: C.int32_t(g.Width), height: C.int32_t(g.CellHeight), advance: C.int32_t(gameCaptionAdvance(g)), top: C.float(float64(ascent+descent-g.CellHeight)/2 - float64(ascent))})
		if g.Symbol {
			report.Symbols++
		}
	}
	if len(cells) == 0 {
		return nil, report, "", nil
	}
	var fail C.x5_win_error
	var id C.uint64_t
	pathID := &id
	if symbolsOnly {
		pathID = nil
	}

	var pin runtime.Pinner
	pin.Pin(unsafe.SliceData(img.Pix))
	defer pin.Unpin()
	page := C.x5_bitmap_page{pixels: (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(img.Pix))), width: C.int(bounds.Dx()), height: C.int(bounds.Dy())}
	native := C.x5_bitmap_font(w.native, w.font.resource, C.X5_GAME_SYMBOLS, 16, C.int(ascent), C.int(descent), &page, 1, unsafe.SliceData(cells), C.size_t(len(cells)), pathID, &fail)
	if native == nil {
		return nil, report, "", fmt.Errorf("GameFont %s: %s", source.SHA, C.GoString(&fail.text[0]))
	}
	if symbolsOnly {
		return native, report, "", nil
	}
	return native, report, fmt.Sprintf("[font=res://bonasusx5-gamefont-%d.tres]", id), nil
}
func (w *Window) UseGameCaptionFont(face theme.FontFace, b *gametext.CaptionBanks) (CaptionFont, error) {
	info, e := w.UseCaptionFont(face)
	if e != nil || b == nil {
		return info, e
	}
	v := &w.font.game
	if v.source == b {
		return info, nil
	}
	if err := w.requireNoNativeControls(); err != nil {
		return info, err
	}
	candidate := gameFontPair{source: b}
	small, smallInfo, smallTag, e := w.makeGameFont(b.Small, 14, 4, false)
	if e != nil {
		return info, e
	}
	candidate.small = small
	large, largeInfo, largeTag, e := w.makeGameFont(b.Large, 17, 5, false)
	if e != nil {
		candidate.close()
		return info, e
	}
	candidate.large = large
	if largeInfo.Symbols != 0 {
		candidate.plain, _, _, e = w.makeGameFont(b.Large, 17, 5, true)
		if e != nil {
			candidate.close()
			return info, e
		}
	}
	candidate.smallTag, candidate.largeTag = smallTag, largeTag
	w.closeTextProbe()
	v.close()
	*v = candidate
	w.font.info.Small, w.font.info.Large = &smallInfo, &largeInfo
	return w.font.info, nil
}

func (w *Window) glyphForeground(text string, role int) string {
	pair := &w.font.game
	return projectGameCaption(text, role, pair.source, pair.smallTag, pair.largeTag)
}
