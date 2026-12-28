//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "plot_art.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

type waterBonusFlag struct{ declared, cast bool }

type waterBonusArt struct {
	source  assets.Source
	casters map[string]waterBonusFlag
}

type waterBonusProfile struct{ active, overlay *waterBonusArt }

func (p waterBonusProfile) refraction(tag string) (bool, error) {
	if p.active == nil {
		return false, errors.New("missing active bonus art document")
	}
	base, ok := p.active.casters[tag]
	if !ok {
		return false, fmt.Errorf("unresolved active bonus art %q in %s", tag, p.active.source.Path)
	}
	if p.overlay != nil {
		if p.overlay.casters == nil {
			return false, errors.New("missing selected bonus art definitions")
		}
		if flag := p.overlay.casters[tag]; flag.declared {
			return flag.cast, nil
		}
	}
	return base.cast, nil
}

func loadWaterBonusArt(c *assets.Catalog, path string, cp xmlhost.CodePage) (*waterBonusArt, error) {
	if c == nil {
		return nil, errors.New("missing water bonus art catalog")
	}
	var cursor xmlhost.Cursor
	if err := cursor.LoadWithCodePage(c, path, cp); err != nil {
		return nil, err
	}
	if cursor.Tag() != "Civ4ArtDefines" || cursor.ChildrenByTag("BonusArtInfos") != 1 || !cursor.ChildByTag("BonusArtInfos") {
		return nil, errors.New("expected one BonusArtInfos table")
	}
	doc := &waterBonusArt{source: cursor.Source, casters: make(map[string]waterBonusFlag)}
	for ok := cursor.ChildByTag("BonusArtInfo"); ok; ok = cursor.NextSiblingByTag("BonusArtInfo") {
		if cursor.ChildrenByTag("Type") != 1 || !cursor.ChildByTag("Type") {
			return nil, errors.New("expected one bonus art type")
		}
		tag := cursor.Text()
		cursor.Parent()
		if _, duplicate := doc.casters[tag]; tag == "" || duplicate {
			return nil, fmt.Errorf("empty or duplicate bonus art type %q", tag)
		}

		var flag waterBonusFlag
		switch cursor.ChildrenByTag("bRefractionCastor") {
		case 0:
		case 1:
			cursor.ChildByTag("bRefractionCastor")
			v, err := cursor.Bool()
			if err != nil {
				return nil, fmt.Errorf("bonus art %q: %w", tag, err)
			}
			flag = waterBonusFlag{declared: true, cast: v}
			cursor.Parent()
		default:
			return nil, fmt.Errorf("duplicate bRefractionCastor in %q", tag)
		}
		doc.casters[tag] = flag
	}
	return doc, nil
}

func (c unitSpatialPoseCalls) waterBonusCaster(art *waterBonusProfile, id int) (bool, error) {
	if art == nil || art.active == nil || id < 0 || int(C.int(id)) != id {
		return false, errors.New("invalid visible water bonus art input")
	}
	h, err := postMenuOwner(c.provider)
	if err != nil {
		return false, err
	}
	if h != c.host {
		return false, errors.New("water bonus belongs to another SDK owner")
	}
	var name *C.char
	var failure C.x5_failure
	if C.x5_plot_bonus_art_tag_v1(c.provider.Handle, c.provider.Base, C.int(id), &name, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(c.provider); err != nil {
		return false, err
	}
	if name == nil {
		return false, errors.New("missing active bonus art tag")
	}
	tag, err := h.codePage.Decode([]byte(C.GoString(name)))
	if err != nil {
		return false, err
	}
	if tag == "" {
		return false, errors.New("empty active bonus art tag")
	}
	return art.refraction(tag)
}
