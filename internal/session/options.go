//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "basic.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
)

type Option struct {
	BasicInfo
	Default bool
}

type OptionsResult struct {
	Player, Graphics []Option
	Sources          []assets.Source
	Globals          Result
}

func readOptions(p gamecore.Provider, host *services) (r OptionsResult, err error) {
	end, e := host.beginInfoRecords()
	if e != nil {
		return r, e
	}
	defer end()
	for index, target := range []*[]Option{&r.Player, &r.Graphics} {
		var data C.x5_info_types
		var diag C.x5_failure
		var ok C.int
		if index == 0 {
			ok = C.x5_player_options_v1(p.Handle, p.Base, &data, &diag)
		} else {
			ok = C.x5_graphic_options_v1(p.Handle, p.Base, &data, &diag)
		}
		if ok != 0 {
			defer C.x5_free_info_rows_v1(&data)
		}
		if host.err != nil {
			return r, host.err
		}
		if len(host.open) != 0 {
			return r, fmt.Errorf("SDK retained %d XML cursors after loading options", len(host.open))
		}
		if ok == 0 {
			return r, errors.New(C.GoString(&diag.text[0]))
		}
		items := make([]Option, int(data.count))
		for i, row := range unsafe.Slice(data.items, len(items)) {
			items[i].BasicInfo, err = host.copyInfo(row)
			if err != nil {
				return r, err
			}
			items[i].Default = row.default_value != 0
		}
		*target = items
	}
	players, graphics, err := loadedOptionCounts(p)
	if err != nil {
		return r, err
	}

	if players != len(r.Player) || graphics < 0 || graphics > len(r.Graphics) {
		return r, errors.New("profile options exceed the loaded SDK catalog")
	}
	if err := host.resolveOptions(r.Player, r.Graphics[:graphics]); err != nil {
		return r, err
	}
	r.Sources = append([]assets.Source(nil), host.sources...)
	return r, nil
}

func (h *services) resolveOptions(players, graphics []Option) error {
	if h.playerPreferences != nil || h.graphicsPreferences != nil {
		if len(h.playerPreferences) != len(players) || len(h.graphicsPreferences) != len(graphics) {
			return fmt.Errorf("PFL player/graphics options %d/%d differ from active SDK %d/%d", len(h.playerPreferences), len(h.graphicsPreferences), len(players), len(graphics))
		}
		return nil
	}
	h.playerPreferences, h.graphicsPreferences = optionDefaults(players), optionDefaults(graphics)
	return nil
}

func optionDefaults(rows []Option) []bool {
	flags := make([]bool, len(rows))
	for i, opt := range rows {
		flags[i] = opt.Default
	}
	return flags
}

func LoadOptions(path string, catalog *assets.Catalog) (r OptionsResult, err error) {
	if catalog == nil {
		return r, errors.New("options require an active catalog")
	}
	host := &services{xmlService: xmlService{catalog: catalog}}
	r.Globals, err = runGlobals(path, host, gamecore.WithCoreDataProvider, func(p gamecore.Provider) error {
		if _, err := readGlobalTypes(p, host); err != nil {
			return err
		}
		if _, err := readBasicInfos(p, host); err != nil {
			return err
		}
		r, err = readOptions(p, host)
		return err
	})
	return
}

func ClientOption(p gamecore.Provider, graphic bool, index int64) (bool, error) {
	if err := Check(p); err != nil {
		return false, err
	}
	h := activeClient.Load().host
	flags := h.playerPreferences
	if graphic {
		flags = h.graphicsPreferences
	}
	if index < 0 || index >= int64(len(flags)) {
		return false, fmt.Errorf("option %d outside active catalog of %d", index, len(flags))
	}
	return flags[index], nil
}
