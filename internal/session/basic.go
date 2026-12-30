//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "basic.h"
#include <stdlib.h>
*/
import "C"
import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/xmlhost"
)

type BasicInfo struct {
	Type    string
	TextKey string
}
type BasicInfoResult struct {
	Concepts, NewConcepts, UnitCombats []BasicInfo
	AdditionalFamilies                 map[string][]BasicInfo `json:",omitempty"`
	Sources                            []assets.Source
	Globals                            Result
}

func (c *xmlCursor) locate(path string) C.int {
	if c.owner.basicFamilies != nil {
		name := path[strings.LastIndexByte(path, '/')+1:]
		c.owner.basicFamilies[name] = struct{}{}
	}
	if !c.Cursor.Locate(path) {
		return 0
	}
	families := c.owner.infoFamilies
	if !c.owner.admittingInfos {
		return 1
	}
	builds := path == "Civ4BuildInfos/BuildInfos/BuildInfo"
	if builds {
		c.Cursor.UseElementRows("FeatureStructs")
	}

	for row := c.Cursor; ; {
		if !row.IsComment() {
			if builds {
				if err := c.owner.validateFeatureStructs(row); err != nil {
					c.owner.fail(err)
					return 0
				}
			}
			tag := row
			if tag.ChildByTag("Type") {
				name, err := tag.NarrowText()
				if err != nil {
					c.owner.fail(err)
					return 0
				}
				if name != "" {
					if previous, found := families[name]; found && previous != path {
						c.owner.fail(fmt.Errorf("SDK Info %q belongs to both %s and %s", name, previous, path))
						return 0
					}
					families[name] = path
				}
			}
		}
		if !row.Next() {
			break
		}
	}
	return 1
}

func (host *services) validateFeatureStructs(row xmlhost.Cursor) error {
	if !row.ChildByTag("FeatureStructs") {
		return nil
	}
	remaining := row.NumChildren()
	if remaining != row.ChildrenByTag("FeatureStruct") {
		return errors.New("unexpected element in SDK FeatureStructs")
	}
	if !row.Child() {
		return nil
	}
	for {
		tag := row
		if !tag.ChildByTag("FeatureType") {
			return errors.New("missing FeatureType in SDK FeatureStruct")
		}
		name, err := tag.NarrowText()
		if err != nil {
			return err
		}
		if len(name) >= 256 || host.infoFamilies[name] != "Civ4FeatureInfos/FeatureInfos/FeatureInfo" {
			return fmt.Errorf("FeatureType %q cannot index the active SDK feature array", name)
		}
		if !row.Next() {
			break
		}
	}
	return nil
}

func readBasicInfos(p gamecore.Provider, host *services) (r BasicInfoResult, err error) {
	end, err := host.beginInfoRecords()
	if err != nil {
		return r, err
	}
	defer end()
	host.basicFamilies = map[string]struct{}{"ConceptInfo": {}, "NewConceptInfo": {}, "UnitCombatInfo": {}}
	defer func() { host.basicFamilies = nil }()
	var diag C.x5_failure
	ok := C.x5_load_basic_v1(p.Handle, p.Base, &diag)
	if host.err != nil {
		return r, host.err
	}
	if len(host.open) != 0 {
		return r, fmt.Errorf("SDK retained %d XML cursors after basic Info load", len(host.open))
	}
	if ok == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	r.AdditionalFamilies = make(map[string][]BasicInfo)

	for _, name := range slices.Sorted(maps.Keys(host.basicFamilies)) {
		rows, e := host.readBasicRows(p, name)
		if e != nil {
			return r, e
		}
		switch name {
		case "ConceptInfo":
			r.Concepts = rows
		case "NewConceptInfo":
			r.NewConcepts = rows
		case "UnitCombatInfo":
			r.UnitCombats = rows
		default:
			r.AdditionalFamilies[name] = rows
		}
	}
	r.Sources = append([]assets.Source(nil), host.sources...)
	return r, nil
}

func (host *services) readBasicRows(p gamecore.Provider, name string) ([]BasicInfo, error) {
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var native C.x5_info_types
	var diag C.x5_failure
	if C.x5_basic_family_v1(p.Handle, p.Base, key, &native, &diag) == 0 {
		return nil, errors.New(C.GoString(&diag.text[0]))
	}
	defer C.x5_free_info_rows_v1(&native)
	values := make([]BasicInfo, int(native.count))
	for i, row := range unsafe.Slice(native.items, len(values)) {
		item, err := host.copyInfo(row)
		if err != nil {
			return nil, err
		}
		values[i] = item
	}
	return values, nil
}

func LoadBasicInfos(path string, catalog *assets.Catalog) (r BasicInfoResult, err error) {
	if catalog == nil {
		return r, errors.New("basic Infos require an active catalog")
	}
	host := &services{xmlService: xmlService{catalog: catalog}}
	r.Globals, err = runGlobals(path, host, gamecore.WithCoreDataProvider, func(p gamecore.Provider) error {
		if _, e := readGlobalTypes(p, host); e != nil {
			return e
		}
		r, err = readBasicInfos(p, host)
		return err
	})
	return
}

func (host *services) beginInfoRecords() (func(), error) {
	if host.admittingInfos {
		return nil, errors.New("nested SDK Info load")
	}
	if host.infoFamilies == nil {
		host.infoFamilies = make(map[string]string)
	}
	host.admittingInfos = true
	return func() { host.admittingInfos = false }, nil
}

func (host *services) copyInfo(row C.x5_basic_row) (item BasicInfo, err error) {
	if row._type != nil {
		item.Type = C.GoString(row._type)
		if host.infoWitness == "" {
			host.infoWitness = item.Type
		}
	}
	if row.text != nil || row.text_count != 0 {
		item.TextKey, err = wideText(row.text, row.text_count)
	}
	return item, err
}
