//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "cold.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
	"bonasusx5/internal/xmlhost"
)

func (h *services) coldUpdateReady() bool { return h.cold != nil && h.cold.resumed }

type restoredState struct {
	skippedChecksum bool
	resumed         bool
	python          bool
	statistics      bool
	playerBytes     int
	teamBytes       int
	gameBytes       int
	mapBytes        int
	mapPlots        int
	envelope        *save.Envelope
}

type ColdInit struct {
	AdvancedStartPoints                                  int32
	MapScript                                            string
	Turn, ActivePlayer, Players, Humans, Taken, Playable int
	Victories, CustomMapOptions                          int
}

func WithScenario(p gamecore.Provider, c *assets.Catalog, name string, use func() error) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if !assets.IsWorldBuilder(name) || c == nil || h.catalog != c || h.python == nil || h.mapScript != nil || use == nil {
		return errors.New("scenario requires its active catalog and interpreter")
	}
	h.mapScript = &selectedMap{name: name}
	defer func() { h.mapScript = nil }()
	return use()
}

func savedMapModule(name string) (string, error) {
	if strings.EqualFold(path.Ext(name), ".py") {
		name = name[:len(name)-3]
	}
	if name == "" || strings.ContainsAny(name, "./\\:\x00") {
		return "", fmt.Errorf("invalid saved map identity %q", name)
	}
	return name, nil
}

func WithSavedMap(p gamecore.Provider, c *assets.Catalog, name string, use func() error) error {
	if assets.IsWorldBuilder(name) {
		return WithScenario(p, c, name, use)
	}
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if c == nil || h.catalog != c || h.python == nil || h.mapScript != nil || use == nil {
		return errors.New("saved map requires its active catalog and interpreter")
	}
	stem, err := savedMapModule(name)
	if err != nil {
		return err
	}
	h.mapScript = &selectedMap{name: stem}
	defer func() { h.mapScript = nil }()
	return use()
}

func checkSavedMod(e *save.Envelope, catalog *assets.Catalog, codePage xmlhost.CodePage) error {
	required, err := codePage.Decode(e.RequiredMod)
	if err != nil {
		return err
	}
	required, err = save.ModName(required)
	if err != nil {
		return err
	}
	if !strings.EqualFold(required, catalog.ModName()) {
		return fmt.Errorf("saved mod %q differs from mounted mod %q", required, catalog.ModName())
	}
	return nil
}

func RestoreSavedInit(p gamecore.Provider, e *save.Envelope) (ColdInit, error) {
	return restoreSavedInit(p, e, nil)
}

func restoreSavedInit(p gamecore.Provider, e *save.Envelope, validateTagged func(SaveInfo) error) (result ColdInit, err error) {
	host, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	if e == nil || host.mapScript == nil || host.gameConfigured || host.gameStarted || host.cold != nil {
		return result, errors.New("cold InitCore requires a fresh session and selected saved map")
	}
	if err = checkSavedMod(e, host.catalog, host.codePage); err != nil {
		return result, err
	}
	if validateTagged == nil && host.catalog.ModName() != "" {
		version, err := getDefineInt(p, "SAVE_VERSION")
		if err != nil {
			return result, err
		}
		if err = e.CheckSDKVersion(version); err != nil {
			return result, err
		}
	}
	if (validateTagged != nil) != (host.campaignCache != "") {
		return result, errors.New("saved InitCore reader does not match the mounted campaign profile")
	}
	if validateTagged == nil {
		if err = p.InitLayout().AdmitAllocations(e.InitCore); err != nil {
			return result, err
		}
	}
	if !host.coresPrepared {
		if err = PrepareInitCores(p); err != nil {
			return result, err
		}
	}
	input := &initInput{reader: save.NewReader(e.InitCore)}
	var info SaveInfo
	err = readInitOnProvider(p, input, &info)
	if err == nil {
		err = e.Verify(input.contribution)
	}
	clear(input.contribution)
	if err != nil {
		return result, err
	}
	if assets.IsWorldBuilder(host.mapScript.name) {
		if info.MapScript != host.mapScript.name {
			return result, fmt.Errorf("saved WorldBuilder identity %q differs from selection %q", info.MapScript, host.mapScript.name)
		}
	} else {
		stem, err := savedMapModule(info.MapScript)
		if err != nil {
			return result, err
		}
		if !strings.EqualFold(stem, host.mapScript.name) {
			return result, fmt.Errorf("saved map %q differs from selected module %q", info.MapScript, host.mapScript.name)
		}
	}
	if validateTagged != nil {
		if err = validateTagged(info); err != nil {
			return result, err
		}
	}
	var out C.x5_cold_init
	var failure C.x5_failure
	if C.x5_apply_saved_init_v1(p.Handle, p.Base, &out, &failure) == 0 {
		err = errors.New(C.GoString(&failure.text[0]))
		host.fail(err)
		return result, err
	}
	if err = Check(p); err != nil {
		return result, err
	}
	result = ColdInit{AdvancedStartPoints: int32(out.advanced_points), MapScript: info.MapScript, Turn: int(out.turn), ActivePlayer: int(out.active),
		Players: int(out.players), Humans: int(out.humans), Taken: int(out.taken), Playable: int(out.playable),
		Victories: int(out.victories), CustomMapOptions: int(out.options)}
	host.cold = &restoredState{envelope: e}
	return result, nil
}
