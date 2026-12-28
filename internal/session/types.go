//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "types.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/xmlhost"
)

type GlobalTypesResult struct {
	Footsteps, FootstepTags, ArtStyles, Flavors []string
	Sources                                     []assets.Source
	Globals                                     Result
}

func copySDKStrings(list C.x5_sdk_strings, cp xmlhost.CodePage) ([]string, error) {
	if list.count < 0 {
		return nil, errors.New("negative SDK array length")
	}
	result := make([]string, int(list.count))
	for i := range result {
		var data *C.char
		var size C.size_t
		if C.x5_sdk_string_view_v1(list, C.int32_t(i), &data, &size) == 0 || uint64(size) > math.MaxInt32 {
			return nil, fmt.Errorf("invalid SDK string at %d", i)
		}
		text, err := cp.Decode([]byte(C.GoStringN(data, C.int(size))))
		if err != nil {
			return nil, err
		}
		result[i] = text
	}
	return result, nil
}

func globalTypesUnowned(p gamecore.Provider) error {
	var diag C.x5_failure
	if C.x5_global_types_unowned_v1(p.Handle, p.Base, &diag) == 0 {
		return fmt.Errorf("SDK global type array ownership: %s", C.GoString(&diag.text[0]))
	}
	return nil
}

func readGlobalTypes(p gamecore.Provider, host *services) (GlobalTypesResult, error) {
	if err := globalTypesUnowned(p); err != nil {
		return GlobalTypesResult{}, err
	}
	var native C.x5_global_types
	var diag C.x5_failure
	var r GlobalTypesResult
	initialMessages, initialSources := len(host.messages), len(host.sources)
	previous := host.admit
	host.admit = admitGlobalTypes
	defer func() { host.admit = previous }()
	ok := C.x5_load_global_types_v1(p.Handle, p.Base, &native, &diag)
	if host.err != nil {
		return r, host.err
	}
	if len(host.open) != 0 {
		return r, fmt.Errorf("SDK retained %d XML cursors", len(host.open))
	}
	if len(host.messages) > initialMessages {
		return r, fmt.Errorf("SetGlobalTypes reported: %s", host.messages[len(host.messages)-1])
	}
	if ok == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	var err error
	for _, field := range []struct {
		src C.x5_sdk_strings
		dst *[]string
	}{{native.footsteps, &r.Footsteps}, {native.footstep_tags, &r.FootstepTags}, {native.art_styles, &r.ArtStyles}, {native.flavors, &r.Flavors}} {
		*field.dst, err = copySDKStrings(field.src, host.codePage)
		if err != nil {
			return GlobalTypesResult{}, err
		}
	}
	r.Sources = append([]assets.Source(nil), host.sources[initialSources:]...)
	return r, nil
}

func LoadGlobalTypes(path string, catalog *assets.Catalog) (r GlobalTypesResult, err error) {
	if catalog == nil {
		return r, errors.New("global types require an asset catalog")
	}
	host := &services{xmlService: xmlService{catalog: catalog}}
	r.Globals, err = runGlobals(path, host, gamecore.WithCoreDataProvider, func(p gamecore.Provider) error {
		r, err = readGlobalTypes(p, host)
		return err
	})
	return
}

func admitGlobalTypes(doc *xmlhost.Cursor) error {
	c := *doc
	if !c.Locate("Civ4Types") {
		return errors.New("SetGlobalTypes requires a Civ4Types root")
	}
	limits := C.x5_enum_capacity_v1()

	for _, f := range []struct {
		path     string
		capacity C.int32_t
	}{
		{"FunctionTypes/FunctionType", limits.functions},
		{"ContactTypes/ContactType", limits.contacts},
		{"DiplomacyPowerTypes/DiplomacyPowerType", limits.diplomacy_power},
		{"AutomateTypes/AutomateType", limits.automation},
		{"DirectionTypes/DirectionType", limits.directions},
	} {
		n := c.ElementsByTag("Civ4Types/" + f.path)
		if n > int(f.capacity) {
			return fmt.Errorf("%s has %d records, active SDK enum holds %d", f.path, n, f.capacity)
		}
	}

	keys := make(map[string]struct{})
	err := globalTypeChildren(&c, "FootstepAudioTypes", "FootstepAudioType", func(item xmlhost.Cursor) error {
		keys[item.Text()] = struct{}{}
		return nil
	})
	if err != nil {
		return err
	}
	return globalTypeChildren(&c, "FootstepAudioTags", "FootstepAudioTag", func(item xmlhost.Cursor) error {
		if !item.Child() {
			return nil
		}
		for item.IsComment() {
			if !item.Next() {
				return nil
			}
		}
		key := item.Text()
		if key == "NONE" || key == "" {
			return nil
		}
		if _, ok := keys[key]; !ok {
			return fmt.Errorf("footstep tag references %q outside FootstepAudioTypes", key)
		}
		return nil
	})
}

func globalTypeChildren(c *xmlhost.Cursor, container, tag string, visit func(xmlhost.Cursor) error) error {
	c.Locate("Civ4Types")
	if c.ChildrenByTag(container) > 1 {
		return fmt.Errorf("duplicate %s containers make the SDK count and traversal disagree", container)
	}
	if !c.ChildByTag(container) || !c.Child() {
		return nil
	}
	for {
		if !c.IsComment() {
			if c.Tag() != tag {
				return fmt.Errorf("unexpected %s in %s", c.Tag(), container)
			}
			if err := visit(*c); err != nil {
				return err
			}
		}
		if !c.Next() {
			return nil
		}
	}
}
