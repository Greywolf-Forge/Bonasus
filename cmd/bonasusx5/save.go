package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"bonasusx5/internal/platform"
	"bonasusx5/internal/save"
)

type saveStage int

const (
	inspectOnly saveStage = iota
	restoreCore
	restoreGame
	restoreGrid
	restoreTeams
	restorePlayers
	restoreStats
	restorePython
	restoreResume
)

type resumeOptions struct {
	sectionHashes                                            bool
	language                                                 languageChoice
	audioServer                                              string
	move, route                                              plotFlag
	slices, aiTurns, acp                                     int
	endTurn, autoRun                                         bool
	saveTo, directory, ini, profileFile, personal, documents string

	playProfile bool
	localData   string
}

type saveStatisticsDisplay struct {
	Map                                                 string
	Bytes, Era, UnitTypes, BuildingTypes, ReligionTypes int
}

type savePythonDisplay struct {
	Bytes  int
	Called bool
}

type savePlayersDisplay struct{ Bytes, Slots, Alive, Humans, LivingHumans, Cities, Units, Population int }

type saveTeamsDisplay struct{ Bytes, Slots, Alive, Cities, Population, KnownTechs int }

type saveViewDisplay struct {
	Player, Team, Hidden, Remembered, Visible int
}

type saveSpan struct {
	Bytes  int
	SHA256 string
}

func describeSaveSpan(data []byte) saveSpan {
	return saveSpan{len(data), fmt.Sprintf("%x", sha256.Sum256(data))}
}

type savedRecordDigest struct {
	Owner int
	Kind  string
	ID    int32
	saveSpan
}
type saveBreakdown struct {
	Sections map[string]saveSpan
	Records  []savedRecordDigest
}

type saveInitDisplay struct {
	Breakdown                                  *saveBreakdown         `json:",omitempty"`
	Resume                                     json.RawMessage        `json:",omitempty"`
	PythonState                                *savePythonDisplay     `json:",omitempty"`
	Statistics                                 *saveStatisticsDisplay `json:",omitempty"`
	PlayerState                                *savePlayersDisplay    `json:",omitempty"`
	View                                       *saveViewDisplay       `json:",omitempty"`
	Teams                                      *saveTeamsDisplay      `json:",omitempty"`
	Map                                        *saveMapDisplay        `json:",omitempty"`
	Game                                       *saveGameDisplay       `json:",omitempty"`
	MapScript                                  string
	Active                                     *saveActiveDisplay `json:",omitempty"`
	Turn, Players, Victories, CustomMapOptions int
}

type saveMapDisplay struct {
	Bytes, Width, Height, Plots, Land, Owned, Areas, Assigned, TopLatitude, BottomLatitude int
	WrapX, WrapY                                                                           bool
}

type saveGameDisplay struct {
	LastReplayText                                                             string
	Bytes, Turn, Elapsed, Cities, ActivePlayer, ReplayMessages, LastReplayTurn int
	MapSeed, SyncSeed                                                          uint32
}

type saveActiveDisplay struct {
	AdvancedStartPoints                                                               int32
	Turn, ActivePlayer, Players, Humans, Taken, Playable, Victories, CustomMapOptions int
}

func inspectSave(args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("inspect-save", flag.ContinueOnError)
	flags.SetOutput(out)
	destination := flags.String("copy-to", "", "atomically publish a verified copy (requires --gamecore)")
	provider := flags.String("gamecore", "", "optional frozen BTS provider for original SDK checksum verification")
	tagged := flags.Bool("tagged-init-header", false, "inspect CvTaggedSaveFormatWrapper class maps and the first object without loading a provider")
	nativeTagged := flags.Bool("native-tagged-setup", false, "inspect tagged InitCore through the mounted native port without restoring the world")
	through := flags.String("restore-through", "", "restore the active game through init, game, map, teams, players, statistics, python or resume")
	restore := flags.Bool("restore-init", false, "restore the active single-player InitCore with its original map module")
	installation := flags.String("civ4-root", "", "installed Civilization IV root for active restoration")
	mod := flags.String("mod", "", "selected BTS mod for the restoration profile")
	var resume resumeOptions
	flags.BoolVar(&resume.sectionHashes, "section-hashes", false, "hash original serialized sections and player records; requires --restore-through statistics or later")
	flags.Var(&resume.move, "move", "order the restored selected group to this X,Y plot before any updates")
	flags.Var(&resume.route, "path-to", "query the restored selected group route to this X,Y plot")
	flags.IntVar(&resume.slices, "slices", 0, "number of SDK updates after cold resume")
	flags.IntVar(&resume.aiTurns, "ai-turns", 0, "advance an AI-only restored game by this many turns")
	flags.IntVar(&resume.acp, "acp", 0, "Windows code page of the restored session (0 selects the common 1250/1252 subset)")
	flags.BoolVar(&resume.endTurn, "end-turn", false, "submit the local seat's SDK turn-complete message before advancing")
	flags.StringVar(&resume.audioServer, "audio-server", "", "PulseAudio server for restored game sound playback")
	flags.BoolVar(&resume.autoRun, "autorun", false, "enable the original application's automatic simulation mode")
	flags.StringVar(&resume.saveTo, "save-to", "", "publish the live resumed world after processing updates")
	flags.StringVar(&resume.directory, "saves-dir", "", "single-player autosave directory for the resumed game")
	flags.StringVar(&resume.profileFile, "profile-file", "", "active retail user profile (.pfl) for restored game settings")
	flags.BoolVar(&resume.playProfile, "play-profile", false, "run the application scripts with a detached copy of the profile that play would select")
	flags.StringVar(&resume.localData, "local-data-dir", "", "local BTS application data directory containing Profiles")
	resume.language.bind(flags)
	flags.StringVar(&resume.personal, "personal-dir", "", "selected personal BTS directory containing PublicMaps and mods")
	flags.StringVar(&resume.documents, "documents-dir", "", "explicit Documents directory for original Python scripts")
	flags.StringVar(&resume.ini, "ini", "", "active CivilizationIV.ini for the restoration profile")
	path := flags.String("file", "", "existing BTS save file")
	maxFile := flags.Int64("file-budget", 128<<20, "maximum snapshot bytes")
	maxWorld := flags.Int64("world-budget", 256<<20, "maximum inflated world bytes")
	snapshotFD := flags.Int("snapshot-fd", -1, "inherited read-only snapshot for an internal save verification")
	reportFD := -1
	flags.Func("report-fd", "inherited writable regular-file descriptor for the JSON report; diagnostics keep standard I/O", func(value string) error {
		fd, e := strconv.Atoi(value)
		if e != nil || fd < 3 {
			return errors.New("--report-fd requires an inherited descriptor >= 3")
		}
		reportFD = fd
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *nativeTagged && (*installation == "" || *mod == "" || *provider != "" || *restore || *through != "" || *destination != "") {
		return errors.New("--native-tagged-setup requires --civ4-root and --mod without a separate provider, copy or restore")
	}
	if reportFD >= 0 {
		if *maxWorld <= 0 || *maxWorld == math.MaxInt64 {
			return errors.New("invalid inspect-save report byte budget")
		}
		report, e := openSaveReportFD(reportFD)
		if e != nil {
			return e
		}
		defer func() {
			if closeErr := report.Close(); closeErr != nil {
				err = errors.Join(err, closeErr)
			}
		}()
		out = &saveReportWriter{writer: report, left: *maxWorld}
	}
	if *path == "" || flags.NArg() != 0 || *maxFile <= 0 || *maxFile == math.MaxInt64 {
		return errors.New("inspect-save requires --file and a positive byte budget")
	}
	stages := map[string]saveStage{"": inspectOnly, "init": restoreCore, "game": restoreGame, "map": restoreGrid, "teams": restoreTeams, "players": restorePlayers, "statistics": restoreStats, "python": restorePython, "resume": restoreResume}
	stage, known := stages[*through]
	if !known {
		return fmt.Errorf("unknown save restoration stage %q", *through)
	}
	if resume.slices < 0 || resume.aiTurns < 0 || resume.slices > math.MaxInt32 || resume.aiTurns > math.MaxInt32 || (resume.slices != 0 || resume.aiTurns != 0 || resume.endTurn || resume.move.set || resume.route.set || resume.saveTo != "" || resume.directory != "" || resume.audioServer != "" || resume.autoRun) && stage != restoreResume {
		return errors.New("simulation options require --restore-through resume and nonnegative counts")
	}
	if resume.acp < 0 || resume.acp > math.MaxUint16 || resume.acp != 0 && stage == inspectOnly {
		return errors.New("--acp requires active save restoration and a Windows code page")
	}
	if resume.sectionHashes && stage < restoreStats {
		return errors.New("--section-hashes requires --restore-through statistics or later")
	}
	if *restore && stage == inspectOnly {
		stage = restoreCore
	}
	if stage == inspectOnly && (resume.profileFile != "" || resume.playProfile) {
		return errors.New("a user profile requires active save restoration")
	}
	if stage != inspectOnly && (*provider == "" || *installation == "") {
		return errors.New("save restoration requires --gamecore and --civ4-root")
	}
	var data []byte
	var info os.FileInfo
	if *snapshotFD != -1 {
		if *snapshotFD < 3 || reportFD < 3 || *snapshotFD == reportFD || *path != platform.VerifierInput {
			return errors.New("invalid save verification handles")
		}
		input := os.NewFile(uintptr(*snapshotFD), "verified save")
		if input == nil {
			return errors.New("missing save verification snapshot")
		}
		defer input.Close()
		data, info, err = snapshotFile(input, *maxFile)
	} else {
		data, info, err = snapshotSave(*path, *maxFile)
	}
	if err != nil {
		return err
	}
	if resume.saveTo != "" {
		existing, e := os.Stat(resume.saveTo)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if e == nil && os.SameFile(info, existing) {
			return errors.New("live continuation requires a destination distinct from the loaded save")
		}
	}
	if resume.saveTo != "" && *destination != "" {
		live, err := filepath.Abs(resume.saveTo)
		if err != nil {
			return err
		}
		copyPath, err := filepath.Abs(*destination)
		if err != nil {
			return err
		}
		liveDir, e := os.Stat(filepath.Dir(live))
		if e != nil {
			return e
		}
		copyDir, e := os.Stat(filepath.Dir(copyPath))
		if e != nil {
			return e
		}
		if filepath.Base(live) == filepath.Base(copyPath) && os.SameFile(liveDir, copyDir) {
			return errors.New("the original copy and the live continued save require distinct destinations")
		}
	}
	if *destination != "" {
		if *provider == "" {
			return errors.New("--copy-to requires --gamecore")
		}
		target, e := os.Stat(*destination)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if e == nil && os.SameFile(info, target) {
			return errors.New("a save copy requires a different destination")
		}
	}
	var e *save.Envelope
	var init *saveInitDisplay
	integrity := "requires checksum fields from the loaded SDK InitCore"
	if *provider != "" {
		e, init, err = inspectSaveSDK(*provider, data, *maxWorld, *destination, stage, *installation, *mod, resume)
		integrity = "verified against the original SDK InitCore"
	} else {
		e, err = save.Decode(data, *maxWorld)
	}
	if err != nil {
		return err
	}
	if resume.sectionHashes {
		sections := map[string]saveSpan{"InitCore": describeSaveSpan(e.InitCore), "Python": describeSaveSpan(e.Python), "Interface": describeSaveSpan(e.Interface)}
		remaining := e.World
		for _, part := range []struct {
			name string
			size int
		}{{"Game", init.Game.Bytes}, {"Map", init.Map.Bytes}, {"Teams", init.Teams.Bytes}, {"PlayerState", init.PlayerState.Bytes}, {"Statistics", init.Statistics.Bytes}} {
			if part.size < 0 || part.size > len(remaining) {
				return fmt.Errorf("invalid SDK save boundary for %s", part.name)
			}
			sections[part.name] = describeSaveSpan(remaining[:part.size])
			remaining = remaining[part.size:]
		}
		if len(remaining) != 0 {
			return fmt.Errorf("%d unclaimed SDK world bytes", len(remaining))
		}
		init.Breakdown.Sections = sections
	}
	var header *save.TaggedInitHeader
	var setup *taggedSetup
	if *tagged || *nativeTagged {
		data, err := save.ReadTaggedInitHeader(e.InitCore)
		if err != nil {
			return fmt.Errorf("tagged InitCore header: %w", err)
		}
		header = &data
		if *nativeTagged {
			c, err := mountPlayCatalog(*installation, *mod, resume.ini, resume.personal, resume.documents)
			if err != nil {
				return err
			}
			defer c.Close()
			setup, err = inspectTaggedSetup(c, e, data)
			if err != nil {
				return err
			}
		}
	}
	return json.NewEncoder(out).Encode(struct {
		Version                                      uint32
		File, InitCore, World                        saveSpan
		CompressedBytes, PythonBytes, InterfaceBytes int
		StoredRollup, Integrity                      string
		CopyPath                                     string                 `json:",omitempty"`
		TaggedInitHeader                             *save.TaggedInitHeader `json:",omitempty"`
		TaggedSetup                                  *taggedSetup           `json:",omitempty"`
		SDK                                          *saveInitDisplay       `json:",omitempty"`
	}{e.Version, describeSaveSpan(data), describeSaveSpan(e.InitCore), describeSaveSpan(e.World), e.CompressedBytes, len(e.Python), len(e.Interface), e.StoredRollup, integrity, *destination, header, setup, init})
}

func snapshotSave(path string, maxFile int64) ([]byte, os.FileInfo, error) {
	if maxFile <= 0 || maxFile == math.MaxInt64 {
		return nil, nil, errors.New("invalid snapshot byte budget")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	return snapshotFile(f, maxFile)
}

func snapshotFile(f *os.File, maxFile int64) ([]byte, os.FileInfo, error) {
	if maxFile <= 0 || maxFile == math.MaxInt64 {
		return nil, nil, errors.New("invalid snapshot byte budget")
	}
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxFile {
		return nil, nil, errors.New("input must be a nonempty regular file within the snapshot budget")
	}
	stamp, err := platform.ChangeStamp(f, info)
	if err != nil {
		return nil, nil, err
	}
	data, err := io.ReadAll(io.NewSectionReader(f, 0, maxFile+1))
	if err != nil {
		return nil, nil, err
	}
	after, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	final, err := platform.ChangeStamp(f, after)
	if err != nil {
		return nil, nil, err
	}
	if int64(len(data)) != info.Size() || after.Size() != info.Size() || after.ModTime() != info.ModTime() || stamp != final {
		return nil, nil, errors.New("selected save changed during snapshot")
	}
	return data, info, nil
}
