//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "art.h"
*/
import "C"
import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

type artOwner struct {
	native    *C.x5_art
	loaded    bool
	themePath string
}

func ThemeSource(p gamecore.Provider) (*assets.Catalog, string, error) {
	if e := Check(p); e != nil {
		return nil, "", e
	}
	h := activeClient.Load().host
	if h.art == nil || !h.art.loaded || h.art.themePath == "" || h.catalog == nil {
		return nil, "", errors.New("active DEFAULT_THEME_NAME art record is unavailable")
	}
	return h.catalog, h.art.themePath, nil
}

type UnitArt struct {
	Tag, NIF, KFM                            string
	ActionSound, SelectionSound, PatrolSound int32
}
type ArtResult struct {
	Families map[string]int
	Units    []UnitArt
	Sources  []assets.Source
	Globals  Result
}
type NIFWitness struct {
	Tag, NIF, Header, SHA256   string
	RecordCount, PayloadOffset uint32
	RecordTypes                []string
	Source                     assets.Source
}

func (h *services) closeArt(_ gamecore.Provider) error {
	if h.art == nil {
		return nil
	}
	instance := h.art.native
	h.art = nil
	var diag C.x5_failure
	if C.x5_art_close_v1(instance, &diag) == 0 {
		return errors.New(C.GoString(&diag.text[0]))
	}
	return nil
}

func (h *services) initArt(p gamecore.Provider) error {
	if h.art != nil {
		return nil
	}
	var diag C.x5_failure
	native := C.x5_art_init_v1(p.Handle, p.Base, &diag)
	if native == nil {
		return errors.New(C.GoString(&diag.text[0]))
	}
	h.art = &artOwner{native: native}
	return nil
}

func readArtDefines(p gamecore.Provider, h *services) (r ArtResult, err error) {
	if err := h.initArt(p); err != nil {
		return r, err
	}
	if h.art.loaded {
		return r, errors.New("SDK art defines already loaded")
	}
	if h.catalog == nil {
		return r, errors.New("art defines require an active asset catalog")
	}
	end, err := h.beginInfoRecords()
	if err != nil {
		return r, err
	}
	defer end()
	var diag C.x5_failure
	native := h.art.native
	h.art.loaded = true
	h.readingArt = true
	defer func() { h.readingArt = false }()
	ok := C.x5_art_load_v1(native, &diag)
	if h.err != nil {
		return r, h.err
	}
	if len(h.open) != 0 {
		return r, fmt.Errorf("SDK retained %d XML cursor(s) after art load", len(h.open))
	}
	if ok == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	var view C.x5_art_view
	if C.x5_art_build_v1(native, &view, &diag) == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	if view.theme_path != nil {
		h.art.themePath, err = h.codePage.Decode([]byte(C.GoString(view.theme_path)))
		if err != nil {
			return r, err
		}
		if h.campaignCache != "" {
			h.art.themePath, err = bindCampaignTheme(h.catalog, h.campaignCache, h.art.themePath)
			if err != nil {
				return r, err
			}
		}
	}
	r.Families = make(map[string]int)
	for _, family := range unsafe.Slice(view.families, int(view.family_count)) {
		r.Families[C.GoString(family.family)] = int(family.count)
	}
	r.Units = make([]UnitArt, int(view.unit_count))
	for i, u := range unsafe.Slice(view.units, len(r.Units)) {
		r.Units[i] = UnitArt{C.GoString(u.tag), C.GoString(u.nif), C.GoString(u.kfm), int32(u.action), int32(u.selection), int32(u.patrol)}
	}
	r.Sources = append([]assets.Source(nil), h.sources...)
	return r, nil
}

func InspectUnitArt(catalog *assets.Catalog, r ArtResult, tag string) (w NIFWitness, err error) {
	for _, u := range r.Units {
		if u.Tag != tag {
			continue
		}
		f, src, e := catalog.Open(u.NIF)
		if e != nil {
			return w, e
		}
		defer f.Close()
		hash := sha256.New()
		stream := bufio.NewReader(io.TeeReader(f, hash))
		header, e := nap.ReadNIFContainerHeader(stream, src.Size)
		if e != nil {
			return w, fmt.Errorf("decode %s: %w", u.NIF, e)
		}
		n, e := io.Copy(io.Discard, stream)
		if e != nil {
			return w, e
		}
		if n != src.Size-int64(header.PayloadOffset) {
			return w, io.ErrUnexpectedEOF
		}
		return NIFWitness{Tag: tag, NIF: u.NIF, Header: "Gamebryo File Format, Version " + header.Version,
			SHA256: fmt.Sprintf("%x", hash.Sum(nil)), Source: src, RecordCount: header.RecordCount,
			PayloadOffset: header.PayloadOffset, RecordTypes: header.RecordTypeTable}, nil
	}
	return w, fmt.Errorf("unknown SDK unit art tag %q", tag)
}

func admitArtString(c *xmlCursor, s string) error {
	if !c.owner.readingArt || !strings.HasPrefix(c.Tag(), "TextureBlend") {
		return nil
	}
	parent := c.Cursor
	if !parent.Parent() || parent.Tag() != "TerrainArtInfo" {
		return nil
	}
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' })
	if len(fields)%2 != 0 {
		return fmt.Errorf("SDK TerrainArtInfo.%s expects slot/rotation pairs", c.Tag())
	}
	return nil
}
func LoadArtDefines(path string, catalog *assets.Catalog) (r ArtResult, err error) {
	if catalog == nil {
		return r, errors.New("art defines require an active asset catalog")
	}
	h := &services{xmlService: xmlService{catalog: catalog}}
	r.Globals, err = runGlobals(path, h, gamecore.WithCoreDataProvider, func(p gamecore.Provider) error {
		if _, e := readGlobalTypes(p, h); e != nil {
			return e
		}
		if _, e := readBasicInfos(p, h); e != nil {
			return e
		}
		if e := loadAudio3D(h); e != nil {
			return e
		}
		r, err = readArtDefines(p, h)
		return err
	})
	return
}
