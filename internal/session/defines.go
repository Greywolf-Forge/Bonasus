//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "xml.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
)

var nativeDefineTypes func(gamecore.Provider, map[string]string) error

type defineQuery struct {
	types map[string]string
}

type DefineResult struct {
	Source   []assets.Source
	Messages []string
	Key      string
	Value    int32
	Globals  Result
}

func ReadDefine(path string, catalog *assets.Catalog, file, key string) (r DefineResult, err error) {
	if catalog == nil || key == "" || strings.ContainsRune(file, 0) || strings.ContainsRune(key, 0) {
		return r, errors.New("define lookup requires an asset catalog and a valid key")
	}

	if len("LoadCivXml ()")+len(file) >= 256 {
		return r, errors.New("XML name does not fit the SDK LoadCivXml diagnostic buffer")
	}
	host := &services{xmlService: xmlService{catalog: catalog}}
	r.Key = key
	r.Globals, err = runGlobals(path, host, gamecore.WithCoreDataProvider, func(p gamecore.Provider) error {
		r.Value, err = readDefines(p, host, file, key)
		return err
	})
	r.Source = host.sources
	r.Messages = host.messages
	return
}

func loadDefines(p gamecore.Provider, host *services) error {
	host.defineTypes = map[string]string{
		"FOW_WAS_VISIBLE_COLOR": "", "FOW_MINIMAP_WAS_VISIBLE_COLOR": "",
		"CIV4_VERSION": "", "SAVE_VERSION": "", "MAX_NUM_LANGUAGES": "",
	}
	for _, key := range postDefineKeys() {
		host.defineTypes[key] = ""
	}
	if _, err := readDefines(p, host, "", ""); err != nil {
		return err
	}

	switch host.defineTypes["MAX_NUM_LANGUAGES"] {
	case "":
		return nil
	case "int":
	default:
		return errors.New("SDK MAX_NUM_LANGUAGES has a non-integer type")
	}
	languages, err := getDefineInt(p, "MAX_NUM_LANGUAGES")
	if err == nil && languages <= 0 {
		return fmt.Errorf("SDK MAX_NUM_LANGUAGES must be positive, got %d", languages)
	}
	return err
}

func ApplicationVersions(p gamecore.Provider) (civ, save int32, err error) {
	host, err := preMenuOwner(p)
	if err != nil {
		return 0, 0, err
	}
	var values [2]int32
	for i, key := range [...]string{"CIV4_VERSION", "SAVE_VERSION"} {
		if host.defineTypes[key] != "int" {
			return 0, 0, fmt.Errorf("missing or non-integer SDK define %s", key)
		}
		value, err := getDefineInt(p, key)
		if err != nil {
			return 0, 0, fmt.Errorf("%s: %w", key, err)
		}
		if value <= 0 {
			return 0, 0, fmt.Errorf("invalid SDK %s = %d", key, value)
		}
		values[i] = value
	}
	return values[0], values[1], Check(p)
}

func readDefines(p gamecore.Provider, host *services, file, key string) (int32, error) {
	var filename *C.char
	if file != "" {
		filename = C.CString(file)
		defer C.free(unsafe.Pointer(filename))
	}
	encoded, e := host.codePage.Encode(key)
	if e != nil {
		return 0, e
	}
	types := host.defineTypes
	if types == nil {
		types = make(map[string]string, 1)
	}
	if key != "" {
		types[encoded] = ""
	}
	query := defineQuery{types: types}
	host.define = &query
	defer func() { host.define = nil }()
	var diag C.x5_failure
	ok := C.x5_load_defines_v1(p.Handle, p.Base, filename, &diag)
	if host.err != nil {
		return 0, host.err
	}
	if len(host.open) != 0 {
		return 0, fmt.Errorf("SDK retained %d XML cursors", len(host.open))
	}
	if ok == 0 {
		return 0, errors.New(C.GoString(&diag.text[0]))
	}
	if nativeDefineTypes != nil {
		if err := nativeDefineTypes(p, types); err != nil {
			return 0, err
		}
	}
	if key == "" {
		return 0, nil
	}
	if types[encoded] != "int" {
		return 0, fmt.Errorf("SDK integer define %s is missing or has another type", key)
	}
	return getDefineInt(p, encoded)
}

func getDefineInt(p gamecore.Provider, key string) (int32, error) {
	name := C.CString(key)
	defer C.free(unsafe.Pointer(name))
	var v C.int32_t
	var diag C.x5_failure
	if C.x5_get_define_int_v1(p.Handle, p.Base, name, &v, &diag) == 0 {
		return 0, errors.New(C.GoString(&diag.text[0]))
	}
	return int32(v), nil
}
