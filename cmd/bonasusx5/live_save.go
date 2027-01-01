//go:build bts319 && linux && amd64 && cgo

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/xmlhost"
)

type liveSaveReport struct {
	Deals                                              *[]session.DealSnapshot `json:",omitempty"`
	Path                                               string
	Version                                            uint32
	InitBytes, WorldBytes, PythonBytes, InterfaceBytes int
	WorldSHA256                                        string

	SignPhysical *[]session.MapSignPhysicalObservation `json:",omitempty"`
}

type singlePlayerSaves struct {
	native            session.NativeSaveWriter
	text              *gametext.Catalog
	loaded            *save.Envelope
	catalog           *assets.Catalog
	rt                *script.Runtime
	p                 gamecore.Provider
	codePage          xmlhost.CodePage
	flags             map[string]bool
	directory         string
	isolatedDirectory bool
	autos             []liveSaveReport

	observeSignsPhysical bool
}

func observeSaveDeals(p gamecore.Provider) (*[]session.DealSnapshot, error) {
	if os.Getenv("X5_TRACE_SAVE_DEALS") != "1" {
		return nil, nil
	}
	rows, err := session.CurrentDeals(p)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []session.DealSnapshot{}
	}
	return &rows, nil
}

func observeCommittedSignPhysical(p gamecore.Provider) (*[]session.MapSignPhysicalObservation, error) {
	count, err := session.MapSignCount(p)
	if err != nil {
		return nil, fmt.Errorf("observe committed Sign count: %w", err)
	}
	rows := make([]session.MapSignPhysicalObservation, 0, count)
	for i := 0; i < count; i++ {
		ref, err := session.MapSignAt(p, i)
		if err != nil {
			return nil, fmt.Errorf("observe committed Sign row %d of %d: %w", i, count, err)
		}
		row, err := session.ObserveMapSignPhysical(p, ref)
		if err != nil {
			return nil, fmt.Errorf("observe physical Sign row %d of %d: %w", i, count, err)
		}
		rows = append(rows, row)
	}
	return &rows, nil
}

func (s *singlePlayerSaves) capture(path string, report *liveSaveReport) (*save.Envelope, []byte, error) {
	if s.flags["GAMEOPTION_LOCK_MODS"] {
		return nil, nil, errors.New("locked-assets save requires the installation checksum fields")
	}
	var modPath string
	if s.loaded == nil {
		name, err := s.catalog.ModPath(false)
		if err != nil {
			return nil, nil, err
		}
		modPath, err = s.codePage.Encode(name)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := session.BeforeSave(s.p); err != nil {
		return nil, nil, err
	}
	native, err := s.native.Capture(s.p)
	if err != nil {
		return nil, nil, err
	}
	deals, err := observeSaveDeals(s.p)
	if err != nil {
		return nil, nil, err
	}
	state, err := s.rt.SavePythonState()
	if err != nil {
		return nil, nil, err
	}
	if err = session.Check(s.p); err != nil {
		return nil, nil, err
	}
	env := &save.Envelope{InitCore: native.Init, World: native.World, Python: state}
	var prior []byte
	if s.loaded == nil {
		env.Header = save.Header{Version: native.Version, RequiredMod: []byte(modPath)}
	} else {

		if s.loaded.Version != native.Version {
			return nil, nil, errors.New("loaded and active SDK save versions differ")
		}
		env.Header = s.loaded.Header
		prior = s.loaded.Interface
		env.ChecksumFlag = s.loaded.ChecksumFlag
	}
	env.Interface, err = session.CaptureInterface(s.p, prior)
	if err != nil {
		return nil, nil, err
	}
	*report = liveSaveReport{
		Path: path, Version: env.Version, Deals: deals,
		InitBytes: len(env.InitCore), WorldBytes: len(env.World),
		PythonBytes: len(env.Python), InterfaceBytes: len(env.Interface),
		WorldSHA256: fmt.Sprintf("%x", sha256.Sum256(env.World)),
	}
	return env, native.Checksum, nil
}

type saveOrigin uint8

const (
	saveCheckpoint saveOrigin = iota
	saveSelected
	saveQuick
	saveGroup
	saveAutomatic
)

func (s *singlePlayerSaves) announceWrite(origin saveOrigin) {
	var key string
	switch origin {
	case saveSelected:
		key = "TXT_KEY_SAVING_GAME"
	case saveQuick:
		key = "TXT_KEY_QUICK_SAVING"
	case saveAutomatic:
		key = "TXT_KEY_AUTOSAVING"
	default:
		return
	}
	if err := session.DisplayMessage(s.p, key); err != nil {
		fmt.Fprintf(os.Stderr, "Save notice %s: %v\n", key, err)
	}
}

func (s *singlePlayerSaves) manual(path string) (*liveSaveReport, error) {
	return s.writeManual(path, true)
}

func (s *singlePlayerSaves) writeManual(path string, replace bool) (*liveSaveReport, error) {
	return s.publishManual(path, replace, saveCheckpoint)
}

func (s *singlePlayerSaves) publishManual(path string, replace bool, origin saveOrigin) (*liveSaveReport, error) {
	defer playwatch.File.Enter(playwatch.SaveManual).Leave()
	var report liveSaveReport
	publish := save.PublishFrom
	if !replace {
		publish = save.PublishNewFrom
	}
	err := publish(path, func() (*save.Envelope, []byte, error) {

		if origin != saveGroup {
			if _, err := session.DrainMessages(s.p); err != nil {
				return nil, nil, err
			}
		}
		env, checksum, err := s.capture(path, &report)
		if err != nil {
			return nil, nil, err
		}

		if s.observeSignsPhysical {
			report.SignPhysical, err = observeCommittedSignPhysical(s.p)
			if err != nil {
				return nil, nil, fmt.Errorf("observe physical Signs for manual save %q: %w", path, err)
			}
		}
		s.announceWrite(origin)
		return env, checksum, nil
	})
	if err != nil {
		return nil, err
	}
	return &report, nil
}

func (s *singlePlayerSaves) initial(flags map[string]bool, moment session.AutoSaveMoment) error {
	s.flags = flags
	return s.automatic(moment)
}

func (s *singlePlayerSaves) automatic(moment session.AutoSaveMoment) error {
	defer playwatch.File.Enter(playwatch.SaveAuto).Leave()
	if s.directory == "" {
		dir, err := os.MkdirTemp("", "bonasusx5-saves-")
		if err != nil {
			return err
		}
		s.directory = dir
	}
	interval, maximum := s.catalog.AutoSaveSettings()
	store := save.AutoStore{Directory: s.directory, Interval: interval, Maximum: maximum}
	var report liveSaveReport
	date := func(turn int32) (string, error) { return session.SaveDate(s.p, turn) }
	path, err := store.Write(moment.Initial, moment.Turn, moment.HasUnits, moment.Disabled, date, func() (*save.Envelope, []byte, error) {
		env, checksum, e := s.capture("", &report)
		if e == nil {
			s.announceWrite(saveAutomatic)
		}
		return env, checksum, e
	})
	if path != "" {
		report.Path = path
		s.autos = append(s.autos, report)
		if errors.Is(err, save.ErrRotationUnavailable) {
			fmt.Fprintf(os.Stderr, "AutoSave %q: %v. This file will not rotate automatically.\n", path, err)
			return nil
		}
	}
	return err
}
