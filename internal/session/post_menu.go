//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "post_menu.h"
*/
import "C"
import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"strings"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/xmlhost"
)

type DefineReference struct {
	Symbol string
	Index  int
}
type PostMenuResult struct {
	Landscapes, Missions []BasicInfo
	Actions              int
}

func (h *services) copyRows(rows C.x5_info_types) ([]BasicInfo, error) {
	items := make([]BasicInfo, int(rows.count))
	for i, row := range unsafe.Slice(rows.items, len(items)) {
		item, e := h.copyInfo(row)
		if e != nil {
			return nil, e
		}
		items[i] = item
	}
	return items, nil
}

func postDefineKeys() []string {
	return strings.Fields(C.GoString(C.x5_post_keys_v1()))
}

func (h *services) convertPostDefines(p gamecore.Provider) (map[string]DefineReference, error) {
	refs := make(map[string]DefineReference)
	for _, key := range postDefineKeys() {
		if h.defineTypes[key] != "string" {
			return nil, fmt.Errorf("SDK post define %s is missing or has a non-string type", key)
		}
		k := C.CString(key)
		var name *C.char
		var index C.int32_t
		var diag C.x5_failure
		ok := C.x5_post_symbol_v1(p.Handle, p.Base, k, &name, &index, &diag)
		C.free(unsafe.Pointer(k))
		if ok == 0 {
			return nil, errors.New(C.GoString(&diag.text[0]))
		}
		symbol := C.GoString(name)
		if index < 0 && symbol != "" && symbol != "NONE" {
			return nil, fmt.Errorf("SDK define %s refers to unresolved %q", key, symbol)
		}
		refs[key] = DefineReference{symbol, int(index)}
	}
	var diag C.x5_failure
	if C.x5_apply_post_defines_v1(p.Handle, p.Base, &diag) == 0 {
		return nil, errors.New(C.GoString(&diag.text[0]))
	}
	for key, ref := range refs {
		index, err := getDefineInt(p, key)
		if err != nil {
			return nil, err
		}
		if int(index) != ref.Index {
			return nil, fmt.Errorf("SDK did not convert %s to index %d", key, ref.Index)
		}
		h.defineTypes[key] = "int"
	}
	return refs, nil
}

func loadedActionPrefix(rows []BasicInfo, xml map[string]int, count int, digest hash.Hash) error {
	if len(rows) < count {
		return fmt.Errorf("expected %d native rows, found %d", count, len(rows))
	}
	digest.Reset()
	for index, row := range rows[:count] {
		if _, ok := xml[row.Type]; !ok || row.Type == "" {
			return fmt.Errorf("ordinal %d (%q) has no XML record", index, row.Type)
		}
		digest.Write([]byte(row.Type))
		digest.Write([]byte{'\n'})
	}
	return nil
}

func (h *services) checkActionInputs(p gamecore.Provider, preMenu bool) error {
	h.actionExtensions = p.ActionExtensions()
	if (C.x5_actions_pre_menu_v1() != 0) != preMenu {
		return nil
	}
	prefixes, ok := p.ActionEnumPrefixes()
	if !ok {
		return fmt.Errorf("unqualified action enum layout for GameCore %s", p.ImageSHA256)
	}
	for i, s := range []struct {
		dir, base, record string
		references        []string
	}{
		{"Units", "CIV4MissionInfos", "MissionInfo", []string{"MISSION_SPREAD", "MISSION_SPREAD_CORPORATION", "MISSION_JOIN", "MISSION_CONSTRUCT"}},
		{"Units", "CIV4ControlInfos", "ControlInfo", nil},
		{"Units", "CIV4CommandInfos", "CommandInfo", []string{"COMMAND_PROMOTION", "COMMAND_UPGRADE"}},
		{"Interface", "CIV4InterfaceModeInfos", "InterfaceModeInfo", nil},
	} {
		files := []string{"xml/" + s.dir + "/" + s.base + ".xml"}
		if h.catalog.ModularXML() {
			modules, e := h.catalog.Enumerate("modules\\*_" + s.base + ".xml")
			if e != nil {
				return e
			}
			files = append(files, modules...)
		}
		names := make(map[string]int)
		count := 0
		prefix := prefixes[i]
		digest := sha256.New()
		for _, file := range files {
			var c xmlhost.Cursor
			if e := c.LoadInfo(h.catalog, file, h.codePage, h.actionExtensions); e != nil {
				return e
			}
			if !c.Locate("Civ4" + s.record + "s/" + s.record + "s/" + s.record) {
				continue
			}
			for {
				if !c.IsComment() {
					record := c
					name := ""
					if record.ChildByTag("Type") {
						value, e := record.NarrowText()
						if e != nil {
							return e
						}
						name = value
					}
					_, seen := names[name]
					if name == "" || !seen {
						if name != "" {
							names[name] = count
						}
						if count < prefix.Count {
							digest.Write([]byte(name))
							digest.Write([]byte{'\n'})
						}
						count++
					}
				}
				if !c.Next() {
					break
				}
			}
		}
		if count < prefix.Count {
			return fmt.Errorf("SDK %s enum requires %d addressable Info rows, active profile has %d", s.record, prefix.Count, count)
		}
		origin := "XML"
		if !preMenu && s.record == "MissionInfo" {

			rows, err := h.readBasicRows(p, s.record)
			if err != nil {
				return fmt.Errorf("loaded %s table: %w", s.record, err)
			}
			if len(rows) != 0 {
				if err := loadedActionPrefix(rows, names, prefix.Count, digest); err != nil {
					return fmt.Errorf("loaded %s table: %w", s.record, err)
				}
				origin = "SDK table"
			}
		}
		if hex.EncodeToString(digest.Sum(nil)) != prefix.Digest {
			return fmt.Errorf("active %s %s does not match the first %d native enum ordinals of GameCore %s", s.record, origin, prefix.Count, p.ImageSHA256)
		}
		for _, ref := range s.references {

			family := map[string]string{"MISSION_SPREAD": "Religion", "MISSION_SPREAD_CORPORATION": "Corporation", "MISSION_JOIN": "Specialist", "MISSION_CONSTRUCT": "Building", "COMMAND_PROMOTION": "Promotion", "COMMAND_UPGRADE": "Unit"}[ref]
			if _, ok := names[ref]; ok {
				continue
			}

			if preMenu {
				return fmt.Errorf("early SDK actions require %s", ref)
			}
			suffix := "/" + family + "Info"
			for _, path := range h.infoFamilies {
				if strings.HasSuffix(path, suffix) {
					return fmt.Errorf("SDK %s relative action requires %s", family, ref)
				}
			}
		}
	}
	return nil
}

func readPostMenuGlobals(p gamecore.Provider, h *services) (r PostMenuResult, err error) {

	if h.campaignCache != "" || p.InitBeforeActions() {
		if err = h.prepareInitCores(p); err != nil {
			return r, err
		}
	}
	if err = h.checkActionInputs(p, false); err != nil {
		return r, err
	}
	end, err := h.beginInfoRecords()
	if err != nil {
		return r, err
	}
	defer end()
	var rows C.x5_info_types
	var diag C.x5_failure
	ok := C.x5_landscape_v1(p.Handle, p.Base, &rows, &diag)
	if ok != 0 {
		defer C.x5_free_info_rows_v1(&rows)
	}
	if h.err != nil {
		return r, h.err
	}
	if ok == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	if r.Landscapes, err = h.copyRows(rows); err != nil {
		return r, err
	}
	var missions C.x5_info_types
	var actions C.int32_t
	ok = C.x5_post_menu_v1(p.Handle, p.Base, &missions, &actions, &diag)
	if ok != 0 {
		defer C.x5_free_info_rows_v1(&missions)
	}
	if h.err != nil {
		return r, h.err
	}
	if ok == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	if len(h.open) != 0 {
		return r, fmt.Errorf("SDK retained %d post-menu XML cursors", len(h.open))
	}
	r.Missions, err = h.copyRows(missions)
	r.Actions = int(actions)
	if err == nil {
		h.actions, err = readActions(p, r.Actions)
	}
	return r, err
}
