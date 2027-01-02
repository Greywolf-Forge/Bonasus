//go:build bts319 && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/xmlhost"
)

var inspectPortStatistics func(string, string, *assets.Catalog, *save.Envelope) (*saveInitDisplay, error)

var inspectPrivateStatistics func(string, string, *assets.Catalog, []byte, int64, resumeOptions) (*saveInitDisplay, error)

func savedProfile(header save.Header) (string, error) {
	name, err := xmlhost.CommonACP.Decode(header.RequiredMod)
	if err != nil {
		return "", err
	}
	return save.ModName(name)
}

func inspectSaveSDK(path string, raw []byte, budget int64, destination string, stage saveStage, root, mod string, opts resumeOptions) (*save.Envelope, *saveInitDisplay, error) {
	if inspectPortStatistics != nil && (stage != restoreStats || destination != "" || opts.sectionHashes) {
		return nil, nil, errors.New("campaign preflight requires restore-through statistics")
	}
	var e *save.Envelope
	var catalog *assets.Catalog
	var err error
	var info session.SaveInfo
	var local *gamecore.Selection
	if stage >= restoreCore {
		catalog, err = mountPlayCatalog(root, mod, opts.ini, opts.personal, opts.documents)
		if err != nil {
			return nil, nil, err
		}
		defer catalog.Close()
		if opts.playProfile {
			opts.profileFile, err = playProfileFile(catalog, opts.profileFile, opts.localData, opts.personal, opts.ini)
			if err != nil {
				return nil, nil, err
			}
		}
		e, err = save.Decode(raw, budget)
		if err == nil && opts.playProfile && catalog.ModName() != "" && inspectPrivateStatistics != nil {
			_, rules, _, lookupErr := gamecore.MountedFiles(catalog)
			if lookupErr != nil {
				return nil, nil, lookupErr
			}
			if gamecore.IsolatedCampaign(rules) || catalog.InstalledModSettings() {
				if stage != restoreStats || destination != "" || opts.sectionHashes {
					return nil, nil, errors.New("campaign preflight requires restore-through statistics")
				}
				name, nameErr := savedProfile(e.Header)
				if nameErr != nil || !strings.EqualFold(name, catalog.ModName()) {
					return nil, nil, errors.New("save does not belong to the selected campaign")
				}
				metadata, verifyErr := inspectPrivateStatistics(root, path, catalog, raw, budget, opts)
				return e, metadata, verifyErr
			}
		}
		if err == nil && inspectPortStatistics != nil {
			s, err := gamecore.Resolve(catalog)
			if err != nil {
				return nil, nil, err
			}
			if s.Authored() {
				local = &s
			} else if _, tagged := gamecore.TaggedSetupImage(s.Rules); tagged {
				metadata, err := inspectPortStatistics(root, path, catalog, e)
				return e, metadata, err
			}
		}
		if err == nil && local != nil {
			info, err = session.VerifyCampaignSave(catalog, e, local)
		} else if err == nil {
			info, err = session.VerifyMountedSave(path, catalog, e, "")
		}
	} else if destination != "" {
		e, info, err = session.CopySave(path, raw, budget, destination)
	} else {
		e, err = save.Decode(raw, budget)
		if err == nil {
			info, err = session.VerifySave(path, e)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	result := &saveInitDisplay{MapScript: info.MapScript, Turn: info.Turn, Players: info.Players, Victories: info.Victories, CustomMapOptions: info.CustomMapOptions}
	if opts.sectionHashes {
		result.Breakdown = &saveBreakdown{}
	}
	if stage >= restoreCore {
		restoreWorld := func(rt *script.Runtime, p gamecore.Provider) error {

			if !opts.playProfile {
				if err := bindProfile(rt, p, opts.profileFile, nil, nil); err != nil {
					return err
				}
			}
			return restoreThrough(rt, p, catalog, e, stage, result, func(restored session.ResumedGame) error {
				deals, err := observeSaveDeals(p)
				if err != nil {
					return err
				}
				saves := singlePlayerSaves{catalog: catalog, rt: rt, p: p, directory: opts.directory, loaded: e}
				var progressed *gameAdvance
				var manual *liveSaveReport
				var route *session.GroupPath
				var moved *session.MoveResult
				drained := 0
				err = session.WithAutoSave(p, saves.automatic, func() error {
					if opts.route.set {
						v, e := session.SelectedPath(p, opts.route.x, opts.route.y)
						if e != nil {
							return e
						}
						route = &v
					}
					if opts.move.set {
						v, e := session.MoveSelection(p, opts.move.x, opts.move.y, false, false, false)
						if e != nil {
							return e
						}
						moved = &v
					}
					if opts.endTurn {
						if e := session.SendTurnComplete(p); e != nil {
							return e
						}
						var e error
						drained, e = session.DrainMessages(p)
						if e != nil {
							return e
						}
					}
					if opts.slices > 0 || opts.aiTurns > 0 {
						var e error
						progressed, e = advanceFrom(p, restored.Entry.Turn, result.PlayerState.LivingHumans != 0, opts.slices, opts.aiTurns)
						if e != nil {
							return e
						}
					}
					if opts.saveTo != "" {
						var e error
						manual, e = saves.manual(opts.saveTo)
						return e
					}
					return nil
				})
				if err != nil {
					return err
				}
				result.Resume, err = json.Marshal(struct {
					Deals     *[]session.DealSnapshot `json:",omitempty"`
					Path      *session.GroupPath      `json:",omitempty"`
					Move      *session.MoveResult     `json:",omitempty"`
					World     session.ResumedGame
					Drained   int
					Advance   *gameAdvance     `json:",omitempty"`
					Manual    *liveSaveReport  `json:",omitempty"`
					AutoSaves []liveSaveReport `json:",omitempty"`
				}{
					Deals: deals, Path: route, Move: moved, World: restored,
					Drained: drained, Advance: progressed, Manual: manual, AutoSaves: saves.autos,
				})
				if err != nil {
					return err
				}
				return nil
			})
		}
		profile := session.Profile{Language: opts.language.resolve(catalog), AudioServer: opts.audioServer, PostMenu: true, AutoRun: opts.autoRun || opts.aiTurns > 0, CodePage: xmlhost.CodePage(opts.acp)}
		profile.LocalCampaign = local
		if inspectPortStatistics != nil {
			profile.CodePage = xmlhost.Windows1252
		}

		var modMap bool
		if catalog.ModName() != "" && !assets.IsWorldBuilder(info.MapScript) {
			source, found, lookupErr := catalog.LookupMap(info.MapScript)
			if lookupErr != nil {
				return nil, nil, lookupErr
			}
			modMap = found && source.Layer == catalog.ModName()
		}
		if stage >= restorePython || modMap {
			profile.VerifiedSave = true
			if err := setupApplicationProfile(catalog, &profile, opts.profileFile); err != nil {
				return nil, nil, err
			}
			if opts.playProfile && profile.StartupProfile != nil {
				profile.StartupProfile.Selection = nil
			}

			_, err = script.WithApplication(path, catalog, profile, func(rt *script.Runtime) error {
				return rt.BindSimulationTabs(&gfc.Owner{}, profile.StartupProfile)
			}, func(rt *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error { return restoreWorld(rt, p) })
		} else {
			bootstrap := session.WithBootstrap
			if stage >= restoreCore && stage <= restoreStats {
				bootstrap = session.WithSaveDataBootstrap
			}
			_, err = bootstrap(path, catalog, profile, func(p gamecore.Provider, t *gametext.Catalog) error {
				return script.WithRuntime(p, catalog, func(rt *script.Runtime) error {
					if e := rt.BindAssets(catalog); e != nil {
						return e
					}
					if e := rt.BindText(t); e != nil {
						return e
					}
					return restoreWorld(rt, p)
				})
			})
		}
		if err != nil {
			return nil, nil, err
		}
		if destination != "" {
			_, err = session.VerifyMountedSave(path, catalog, e, destination)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	return e, result, nil
}

func restoreThrough(rt *script.Runtime, p gamecore.Provider, catalog *assets.Catalog, e *save.Envelope, stage saveStage, result *saveInitDisplay, run func(session.ResumedGame) error) error {
	return rt.WithSavedMap(catalog, result.MapScript, func() error {
		state, err := session.RestoreSavedInit(p, e)
		if err != nil {
			return err
		}
		result.Active = &saveActiveDisplay{AdvancedStartPoints: state.AdvancedStartPoints, Turn: state.Turn, ActivePlayer: state.ActivePlayer, Players: state.Players, Humans: state.Humans, Taken: state.Taken, Playable: state.Playable, Victories: state.Victories, CustomMapOptions: state.CustomMapOptions}
		if stage >= restoreGame {
			g, err := session.RestoreSavedGame(p)
			if err != nil {
				return err
			}
			result.Game = &saveGameDisplay{g.LastReplayText, g.Bytes, g.Turn, g.Elapsed, g.Cities, g.ActivePlayer, g.ReplayMessages, g.LastReplayTurn, g.MapSeed, g.SyncSeed}
		}
		if stage >= restoreGrid {
			m, err := session.RestoreSavedMap(p)
			if err != nil {
				return err
			}
			result.Map = &saveMapDisplay{m.Bytes, m.Width, m.Height, m.Plots, m.Land, m.Owned, m.Areas, m.Assigned, m.TopLatitude, m.BottomLatitude, m.WrapX, m.WrapY}
			view, e := session.CaptureVisibility(p)
			switch {
			case e == nil:
				player, team := view.Perspective()
				hidden, remembered, visible := view.Counts()
				result.View = &saveViewDisplay{player, team, hidden, remembered, visible}
			case !errors.Is(e, session.ErrNoPerspective):
				return e
			}
		}
		if stage >= restoreTeams {
			t, err := session.RestoreSavedTeams(p)
			if err != nil {
				return err
			}
			alive := 0
			for _, row := range t.Teams {
				if row.Alive {
					alive++
				}
			}
			result.Teams = &saveTeamsDisplay{t.Bytes, len(t.Teams), alive, t.Cities, t.Population, t.KnownTechs}
		}
		if stage >= restorePlayers {
			var visit save.PlayerRecordVisitor
			if result.Breakdown != nil {
				visit = func(owner int, kind string, id int32, raw []byte) {
					result.Breakdown.Records = append(result.Breakdown.Records, savedRecordDigest{owner, kind, id, describeSaveSpan(raw)})
				}
			}
			players, err := session.RestoreSavedPlayerRecords(p, visit)
			if err != nil {
				return err
			}
			v := &savePlayersDisplay{Bytes: players.Bytes, Slots: len(players.Players), Cities: players.Cities, Units: players.Units, Population: players.Population}
			for _, row := range players.Players {
				if row.Alive {
					v.Alive++
				}
				if row.Human {
					v.Humans++
					if row.Alive {
						v.LivingHumans++
					}
				}
			}
			result.PlayerState = v
		}
		if stage >= restoreStats {
			v, e := session.RestoreSavedStatistics(p)
			if e != nil {
				return e
			}
			result.Statistics = &saveStatisticsDisplay{v.Map, v.Bytes, v.Era, v.UnitTypes, v.BuildingTypes, v.ReligionTypes}
		}
		if stage >= restorePython {
			v, e := session.RestoreSavedPython(p, rt.LoadPythonState)
			if e != nil {
				return e
			}
			result.PythonState = &savePythonDisplay{v.Bytes, v.Called}
		}
		if stage >= restoreResume {
			restored, err := session.ResumeSavedGame(p)
			if err != nil {
				return err
			}
			return run(restored)
		}
		return nil
	})
}
