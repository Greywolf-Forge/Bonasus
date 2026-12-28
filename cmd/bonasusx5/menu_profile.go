//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/session"
)

const menuSelectionEnv = "BONASUSX5_MENU_SELECTION_FD"

type acceptedSelection struct {
	MapSeed, SyncSeed uint32
	Setup             *session.GameSetup
	Scenario          assets.Scenario
	Seats             []session.Seat
	Edits             *session.ScenarioEdits
}

type menuProfileChange struct {
	args      []string
	mod       string
	choice    string
	selection *acceptedSelection
	save      *os.File
}

func (*menuProfileChange) Error() string { return "restart the application for the selected mod" }

func restartMenuProfile(args []string, s *menuStart) error {
	change := &menuProfileChange{args: args, selection: &acceptedSelection{
		MapSeed: s.mapSeed, SyncSeed: s.syncSeed, Setup: s.setup,
		Scenario: s.row, Seats: s.seats, Edits: s.edits,
	}}
	if s.snapshot != nil {
		f, e := platform.ReadOnly(s.snapshot.file)
		if e != nil {
			return e
		}
		change.save = f
	}
	return change
}
func (c *menuProfileChange) replace() error {
	argv := append([]string{os.Args[0], "play"}, c.args...)
	if c.selection == nil {
		if dir := os.Getenv("X5_CAMPAIGN_DIR"); dir != "" {
			return requestMenu(dir, c.mod, c.choice)
		}
		return platform.Replace(argv, append(hostenv.Child(), returnToMainEnv+"="+menuDestination(c.choice)), nil)
	}
	f, e := platform.Temporary("bonasusx5-menu")
	if e != nil {
		return e
	}
	defer f.Close()
	if e = json.NewEncoder(f).Encode(c.selection); e != nil {
		return e
	}
	meta, e := platform.ReadOnly(f)
	if e != nil {
		return e
	}
	defer meta.Close()
	inputs := map[string]*os.File{menuSelectionEnv: meta}
	if c.save != nil {
		inputs[snapshotFDEnv] = c.save
	}
	return platform.Replace(argv, hostenv.Child(), inputs)
}
func inheritedMenuStart() (*menuStart, error) {
	v, ok := os.LookupEnv(menuSelectionEnv)
	if !ok {
		return nil, nil
	}
	os.Unsetenv(menuSelectionEnv)
	fd, e := strconv.Atoi(v)
	if e != nil || fd < 3 {
		return nil, errors.New("invalid inherited menu descriptor")
	}
	f := os.NewFile(uintptr(fd), "accepted menu selection")
	if f == nil {
		return nil, errors.New("missing accepted menu selection")
	}
	defer f.Close()
	var s acceptedSelection
	if e = json.NewDecoder(f).Decode(&s); e != nil {
		return nil, e
	}
	return &menuStart{mapSeed: s.MapSeed, syncSeed: s.SyncSeed, setup: s.Setup, row: s.Scenario, seats: s.Seats, edits: s.Edits}, nil
}
