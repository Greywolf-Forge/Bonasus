//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_info.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/nap"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"strings"
	"unsafe"
)

func CaptionGameFonts(p gamecore.Provider) (*gametext.CaptionBanks, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	small, err := h.captionBitmapBank(p, "FONTS_SMALLFONT")
	if err != nil {
		return nil, err
	}
	large, err := h.captionBitmapBank(p, "FONTS_GAMEFONT")
	if err != nil {
		return nil, err
	}
	return &gametext.CaptionBanks{Small: small, Large: large}, nil
}

func WorldGameFont(p gamecore.Provider) (*gametext.BitmapBank, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	return h.bitmapBank(p, "FONTS_GAMEFONT")
}

type bitmapBankKey struct {
	tag     string
	caption bool
}

func (h *services) bitmapBank(p gamecore.Provider, tag string) (*gametext.BitmapBank, error) {
	return h.loadBitmapBank(p, tag, false)
}

func (h *services) captionBitmapBank(p gamecore.Provider, tag string) (*gametext.BitmapBank, error) {
	return h.loadBitmapBank(p, tag, true)
}

func (h *services) loadBitmapBank(p gamecore.Provider, tag string, caption bool) (*gametext.BitmapBank, error) {
	key := bitmapBankKey{tag: tag, caption: caption}
	if v := h.font.banks[key]; v != nil {
		return v, nil
	}
	if !caption && h.font.ids == nil {
		return nil, errors.New("GameFont symbols have not been assigned")
	}
	fontPath, err := h.entities.cityBar.path(p, h, tag)
	if err != nil {
		return nil, err
	}
	f, src, err := h.catalog.Open(fontPath)
	if err != nil {
		return nil, err
	}
	img, sum, err := readBitmapImage(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fontPath, err)
	}
	if !caption && h.font.groups == nil {
		groups, err := readFontGroups(p)
		if err != nil {
			return nil, err
		}
		h.font.groups = groups
	}
	var font *gametext.BitmapFont
	if caption {
		font, err = gametext.DecodeCaptionBitmapFont(img)
	} else {
		font, err = gametext.DecodeBitmapFont(img, h.font.groups)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fontPath, err)
	}
	alphabet, err := h.installationAlphabet()
	if err != nil {
		return nil, err
	}
	if len(alphabet) != 0 {
		donor := font
		if src.Overlay || !strings.EqualFold(strings.ReplaceAll(src.Path, `\`, "/"), installationLettersPath) {
			donor, err = h.bitmapLetters()
			if err != nil {
				return nil, err
			}
		}
		if err = font.AddLetters(alphabet, donor); err != nil {
			return nil, fmt.Errorf("%s: %w", fontPath, err)
		}
	}
	bank := &gametext.BitmapBank{Font: font, SHA: sum}
	if h.font.banks == nil {
		h.font.banks = make(map[bitmapBankKey]*gametext.BitmapBank)
	}
	h.font.banks[key] = bank
	return bank, nil
}

func readBitmapImage(f io.ReadCloser) (*image.NRGBA, string, error) {
	raw, err := io.ReadAll(f)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, "", err
	}
	if len(raw) < 18 || raw[16] != 32 || raw[17]&0x10 != 0 {
		return nil, "", errors.New("unsupported GameFont atlas pixel layout")
	}
	img, err := nap.DecodeColorTGA(raw, math.MaxInt64)
	if err != nil {
		return nil, "", err
	}
	return img, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

const installationLettersPath = "res/Fonts/GameFont.tga"

func (h *services) bitmapLetters() (*gametext.BitmapFont, error) {
	if h.font.letters != nil {
		return h.font.letters, nil
	}
	f, _, err := h.catalog.OpenInstallation(installationLettersPath)
	if err != nil {
		return nil, err
	}
	img, _, err := readBitmapImage(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", installationLettersPath, err)
	}
	font, err := gametext.DecodeBitmapFont(img, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", installationLettersPath, err)
	}
	h.font.letters = font
	return font, nil
}

func readFontGroups(p gamecore.Provider) ([]gametext.FontGroup, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	var data C.x5_bitmap_symbols
	var diagnostic C.x5_failure
	if C.x5_bitmap_font_groups(p.Handle, p.Base, &data, &diagnostic) == 0 {
		return nil, errors.Join(errors.New(C.GoString(&diagnostic.text[0])), Check(p))
	}
	defer C.x5_bitmap_font_drop(data.storage)
	if err := Check(p); err != nil {
		return nil, err
	}
	var groups []gametext.FontGroup
	for _, native := range unsafe.Slice(data.groups, int(data.count)) {
		g := gametext.FontGroup{Rows: int(native.rows)}
		for _, w := range unsafe.Slice(native.units, int(native.count)) {

			g.Units = append(g.Units, uint16(w))
		}
		groups = append(groups, g)
	}
	return groups, nil
}
