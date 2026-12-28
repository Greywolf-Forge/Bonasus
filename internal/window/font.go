//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "font.h"
*/
import "C"

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unsafe"
)

type CaptionFont struct {
	Small, Large *CaptionAtlas `json:",omitempty"`
	Face         theme.FontFace
	System       *SystemFontSource `json:",omitempty"`
	Source       *assets.Source    `json:",omitempty"`
}

type SystemFontSource struct {
	Family, Style, File string
	Index               int
}
type screenFont struct {
	sfntFace  int
	synthesis fontSynthesis

	metricUnits map[uint16]int32
	game        gameFontPair
	info        CaptionFont
	resource    *C.x5_font
}

func (f *screenFont) close() {
	f.game.close()
	if f.resource != nil {
		C.x5_font_drop(f.resource)
	}
	*f = screenFont{}
}

func (w *Window) UseCaptionFont(face theme.FontFace) (CaptionFont, error) {
	if e := w.check(); e != nil {
		return CaptionFont{}, e
	}
	if w.font.resource != nil && w.font.info.Face == face {
		return w.font.info, nil
	}
	if err := w.requireNoNativeControls(); err != nil {
		return CaptionFont{}, err
	}
	candidate, _, _, e := w.loadCaptionFont(face)
	if e != nil {
		return CaptionFont{}, e
	}
	w.closeTextProbe()
	w.font.close()
	w.font = candidate
	return w.font.info, nil
}

type fontSynthesis struct {
	bold, italic bool
}

func (s fontSynthesis) flags() C.int {
	var flags C.int
	if s.bold {
		flags |= C.X5_FONT_EMBOLDEN
	}
	if s.italic {
		flags |= C.X5_FONT_OBLIQUE
	}
	return flags
}

func deviceStyle(face theme.FontFace) string {
	switch {
	case face.Bold && face.Italic:
		return "Bold Italic"
	case face.Bold:
		return "Bold"
	case face.Italic:
		return "Italic"
	default:
		return "Regular"
	}
}

func missingStyles(face theme.FontFace, physical string) fontSynthesis {
	style := strings.ToLower(physical)
	return fontSynthesis{
		bold:   face.Bold && !strings.Contains(style, "bold"),
		italic: face.Italic && !strings.Contains(style, "italic") && !strings.Contains(style, "oblique"),
	}
}

func (w *Window) loadCaptionFont(face theme.FontFace) (screenFont, []byte, int, error) {
	f, raw, err := w.resolveCaptionFont(face)
	if err != nil {
		return screenFont{}, nil, 0, err
	}
	if flags := f.synthesis.flags(); flags != 0 {
		var fail C.x5_win_error
		variation := C.x5_font_variation(w.native, f.resource, flags, &fail)
		if variation == nil {
			f.close()
			return screenFont{}, nil, 0, errors.New(C.GoString(&fail.text[0]))
		}
		C.x5_font_drop(f.resource)
		f.resource = variation
	}
	index := f.sfntFace
	if f.info.System != nil {
		index = f.info.System.Index
	}
	return f, raw, index, nil
}

func (w *Window) resolveCaptionFont(face theme.FontFace) (screenFont, []byte, error) {
	c := w.textures.catalog
	if c == nil || face.Family == "" {
		return screenFont{}, nil, errors.New("font requires a mounted profile and an authored face")
	}
	if face.File != "" {
		names := []string{"Resource/" + strings.ReplaceAll(face.File, "\\", "/")}
		f, data, err := w.installedFont(names, nil, face, face.Family)
		if err == nil && f.resource == nil {
			err = fmt.Errorf("%s does not supply requested %s / %s", face.File, face.Family, face.Style)
		}
		return f, data, err
	}
	names, err := c.FontResources()
	if err != nil {
		return screenFont{}, nil, err
	}
	profile, err := w.systemFontProfile()
	if err != nil {
		return screenFont{}, nil, err
	}

	family := face.Family
	for attempts := 0; ; attempts++ {
		f, data, err := w.installedFont(names, profile.faces, face, family)
		if err != nil || f.resource != nil {
			return f, data, err
		}
		next := profile.replacements[strings.ToLower(family)]
		if next == "" {
			break
		}
		if attempts >= len(profile.replacements) {
			return screenFont{}, nil, fmt.Errorf("font replacement cycle for %q", face.Family)
		}
		family = next
	}

	query := face
	query.Family, query.Style = family, deviceStyle(face)
	source, err := profile.match(query)
	if err != nil {
		return screenFont{}, nil, err
	}
	const defaultSans = "Arial"
	if strings.EqualFold(source.Family, family) || strings.EqualFold(family, defaultSans) {
		return w.openSystemFont(face, source)
	}

	f, data, err := w.installedFont(nil, profile.faces, face, defaultSans)
	if err != nil || f.resource != nil {
		return f, data, err
	}
	f, data, err = w.installedFont(names, nil, face, defaultSans)
	if err != nil || f.resource != nil && !f.synthesis.bold {
		return f, data, err
	}

	query.Family = defaultSans
	if f.resource != nil {
		query.Style = "Bold"
	}
	device, err := profile.match(query)
	if err != nil {
		f.close()
		return screenFont{}, nil, err
	}
	if f.resource != nil && !strings.EqualFold(device.Style, query.Style) {
		return f, data, nil
	}
	f.close()
	return w.openSystemFont(face, device)
}

func (w *Window) openSystemFont(face theme.FontFace, source SystemFontSource) (screenFont, []byte, error) {
	data, err := os.ReadFile(source.File)
	if err != nil {
		return screenFont{}, nil, err
	}
	f, err := w.openFont(data, face, source.Family, source.Style, source.Index)
	if err != nil {
		return screenFont{}, nil, fmt.Errorf("%s / %s matched %s / %s in %s (index %d): %w", face.Family, face.Style, source.Family, source.Style, source.File, source.Index, err)
	}
	f.info.System = &source
	return f, data, nil
}

func (w *Window) installedFont(names []string, system []SystemFontSource, face theme.FontFace, family string) (screenFont, []byte, error) {
	styles := []string{deviceStyle(face)}
	switch styles[0] {
	case "Bold Italic":
		styles = append(styles, "Bold", "Italic", "Regular")
	case "Bold", "Italic":
		styles = append(styles, "Regular")
	}
	for _, style := range styles {
		for _, name := range names {
			file, src, err := w.textures.catalog.OpenUI(name)
			if err != nil {
				return screenFont{}, nil, err
			}
			data, err := io.ReadAll(file)
			if err = errors.Join(err, file.Close()); err != nil {
				return screenFont{}, nil, err
			}
			f, err := w.openFont(data, face, family, style, -1)
			if err != nil {
				return screenFont{}, nil, fmt.Errorf("%s: %w", name, err)
			}
			if f.resource != nil {
				f.info.Source = &src
				return f, data, nil
			}
		}
		for _, source := range system {
			if strings.EqualFold(source.Family, family) && strings.EqualFold(source.Style, style) {
				return w.openSystemFont(face, source)
			}
		}
	}
	return screenFont{}, nil, nil
}

func (w *Window) openFont(data []byte, face theme.FontFace, family, style string, index int) (screenFont, error) {
	if len(data) == 0 {
		return screenFont{}, errors.New("empty font resource")
	}
	name, variant := C.CString(family), C.CString(style)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(variant))
	var fail C.x5_win_error
	var actual C.int
	var f screenFont
	if C.x5_font_file(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(data))), C.size_t(len(data)), name, variant, C.int(index), &f.resource, &actual, &fail) == 0 {
		return screenFont{}, errors.New(C.GoString(&fail.text[0]))
	}
	f.info.Face = face
	f.sfntFace = int(actual)
	f.synthesis = missingStyles(face, style)
	return f, nil
}

func (s *scene) applyFont(node nodeRef, class string) {
	if !s.checkNativeGuard() || s.w.font.resource == nil {
		return
	}
	var slot string
	switch class {
	case "RichTextLabel":
		slot = "normal_font"
	case "Label", "Button", "CheckBox", "CheckButton", "OptionButton", "LineEdit", "ItemList", "Tree", "TextEdit":
		slot = "font"
	default:
		return
	}
	native := s.w.font.resource

	if class != "RichTextLabel" && s.w.font.game.plain != nil {
		native = s.w.font.game.plain
	}
	resource := nodeRef(C.x5_font_ref(s.w.native, native))
	s.set(node, "add_theme_font_override", slot, resource)
	s.set(node, "add_theme_font_size_override", slot+"_size", s.w.font.info.Face.Size)
}

func (w *Window) captionSize() int {
	if w.font.resource != nil {
		return w.font.info.Face.Size
	}
	return 14
}
