//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/async"
	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/userprofile"
	"bonasusx5/internal/xmlhost"
)

type Profile struct {
	StartupProfile          *userprofile.Profile
	PresentationDiagnostics *presentationdiag.Journal

	VerifiedSave      bool
	AudioServer       string
	ObserveUnitSound  bool
	Effects           *async.Inbox[TriggeredEffect]
	Window            presentation.Mode
	Input             *InputState
	CheatLevel        int32
	AutoRun           bool
	Progress          *Progress
	Language          int32
	CodePage          xmlhost.CodePage
	PreMenu, PostMenu bool

	Graphics bool

	BindGraphics     func(gamecore.Provider) error
	SourceFileSystem *nap.CurrentSourceFileSystem
	CRTProcess       *CRTProcessInput
	XMLTrace         io.Writer
	CampaignCache    string
	LocalCampaign    *gamecore.Selection
}

type BootstrapResult struct {
	Globals                                                  Result
	ArtStyles, Footsteps, Concepts, NewConcepts, UnitCombats int
	TextKeys, TextAdditions                                  int
	ArtFamilies                                              map[string]int
	PreMenu                                                  *PreMenuResult  `json:",omitempty"`
	PostMenu                                                 *PostMenuResult `json:",omitempty"`
	PlayerOptions, GraphicOptions                            int
	Sources                                                  []assets.Source
}

type BootstrapClient func(gamecore.Provider, *gametext.Catalog) error

func ReadBootstrapData(path string, catalog *assets.Catalog, language int32, codePage xmlhost.CodePage, trace io.Writer) (BootstrapResult, error) {
	return readDetachedData(path, catalog, Profile{Language: language, CodePage: codePage, XMLTrace: trace})
}

func ReadPreMenuData(path string, catalog *assets.Catalog, language int32, codePage xmlhost.CodePage, trace io.Writer) (BootstrapResult, error) {
	return readDetachedData(path, catalog, Profile{Language: language, CodePage: codePage, XMLTrace: trace, PreMenu: true})
}

func ReadPostMenuData(path string, catalog *assets.Catalog, language int32, codePage xmlhost.CodePage, trace io.Writer) (BootstrapResult, error) {
	return readDetachedData(path, catalog, Profile{Language: language, CodePage: codePage, XMLTrace: trace, PostMenu: true})
}

func readDetachedData(path string, catalog *assets.Catalog, profile Profile) (r BootstrapResult, err error) {
	return withStartup(path, catalog, profile, nil, nil, true)
}

func WithBootstrap(path string, catalog *assets.Catalog, profile Profile, client BootstrapClient) (r BootstrapResult, err error) {
	return WithStartup(path, catalog, profile, nil, client)
}

func WithStartup(path string, catalog *assets.Catalog, profile Profile, start func(gamecore.Provider, func() error) error, client BootstrapClient) (BootstrapResult, error) {
	return withStartup(path, catalog, profile, start, client, profile.VerifiedSave)
}

func WithSaveDataBootstrap(path string, catalog *assets.Catalog, profile Profile, client BootstrapClient) (BootstrapResult, error) {
	return withStartup(path, catalog, profile, nil, client, true)
}

func withStartup(path string, catalog *assets.Catalog, profile Profile, start func(gamecore.Provider, func() error) error, client BootstrapClient, matchedRules bool) (r BootstrapResult, err error) {
	if catalog == nil || profile.Language < 0 {
		return r, errors.New("invalid SDK session profile")
	}
	var open gamecore.ProviderOpener
	var e error
	if profile.LocalCampaign != nil {
		path, open, e = localCampaignProvider(catalog, profile.LocalCampaign)
	} else if profile.CampaignCache != "" {
		_, rules, image, err := gamecore.MountedFiles(catalog)
		if err != nil {
			return r, err
		}
		if image == "" {
			return r, errors.New("campaign requires the selected mod's installed native GameCore")
		}
		path = image
		open, e = gamecore.CampaignProvider(rules)
	} else {
		path, open, e = mountedProvider(catalog, path, matchedRules, false)
	}
	if e != nil {
		return r, e
	}
	if _, e := profile.CodePage.Encode(""); e != nil {
		return r, e
	}
	host := &services{campaignCache: profile.CampaignCache, progress: profile.Progress, xmlService: xmlService{catalog: catalog, codePage: profile.CodePage, trace: profile.XMLTrace}, textService: textService{language: profile.Language}}
	host.applicationCRT, e = newApplicationCRTProcess(profile.CRTProcess, &host.pythonLifetime)
	if e != nil {
		return r, e
	}
	host.triggerFeed = profile.Effects
	host.windowSize = profile.Window
	host.presentationDiagnostics = profile.PresentationDiagnostics
	host.sourceFileSystem = profile.SourceFileSystem

	ini := catalog.ApplicationINIPath()
	if ini == "" {
		dir, e := os.MkdirTemp("", "bonasusx5-ini-")
		if e != nil {
			return r, e
		}
		defer func() {
			if cleanup := os.RemoveAll(dir); cleanup != nil {
				err = errors.Join(err, cleanup)
			}
		}()
		ini = filepath.Join(dir, "CivilizationIV.ini")
		if e := os.WriteFile(ini, nil, 0600); e != nil {
			return r, e
		}
	}
	if e = host.initializeApplicationINI(ini); e != nil {
		return r, e
	}
	if profile.ObserveUnitSound {
		host.unitSounds = new(unitSoundObservation)

		defer func() { err = errors.Join(err, host.unitSounds.writeReport(os.Stderr, err)) }()
	}
	var clips *audio.Clips
	if catalog.AudioEnabled() {
		clips, e = prepareAudioClips(catalog, profile.CodePage)
		if e != nil {
			return r, e
		}
	}
	var player *audio.Player
	defer func() {
		if player == nil {
			return
		}
		closeErr := player.Close()
		err = errors.Join(err, closeErr)
		if host.unitSounds != nil {
			host.unitSounds.closeAttempted = true
			if closeErr != nil {
				host.unitSounds.closeError = host.unitSounds.text(closeErr.Error())
			}
		}
	}()
	startAudio := func() error {
		var err error
		player, err = host.openAudioPlayer(profile.AudioServer, clips)
		if err != nil {
			return err
		}
		if player != nil {
			host.output = player.Output
			if host.unitSounds != nil {
				host.unitSounds.outputAttached = true
			}
		}
		return nil
	}
	host.input = profile.Input
	host.cheatLevel = profile.CheatLevel
	host.autoRun = profile.AutoRun
	r.Globals, err = runGlobals(path, host, open, func(p gamecore.Provider) error {
		if err := host.initArt(p); err != nil {
			return err
		}
		entered := false
		var resumeErr error
		resume := func() error {
			if err := Check(p); err != nil {
				return err
			}
			if entered {
				return errors.New("SDK bootstrap already resumed")
			}
			entered = true
			resumeErr = r.load(p, host, profile, client, startAudio)
			return resumeErr
		}
		if start == nil {
			return resume()
		}
		err := start(p, resume)
		if resumeErr != nil && !errors.Is(err, resumeErr) {
			return errors.Join(err, resumeErr)
		}
		if err == nil && !entered {
			return errors.New("application returned without resuming SDK bootstrap")
		}
		return err
	})
	r.Sources = host.sources
	return
}

func (r *BootstrapResult) loadData(p gamecore.Provider, host *services) (*gametext.Catalog, error) {

	options, e := readOptions(p, host)
	if e != nil {
		return nil, fmt.Errorf("LoadPlayerOptions/LoadGraphicOptions: %w", e)
	}
	r.PlayerOptions, r.GraphicOptions = len(options.Player), len(options.Graphics)
	if e := loadDefines(p, host); e != nil {
		return nil, fmt.Errorf("SetGlobalDefines: %w", e)
	}
	types, e := readGlobalTypes(p, host)
	if e != nil {
		return nil, fmt.Errorf("SetGlobalTypes: %w", e)
	}
	r.ArtStyles, r.Footsteps = len(types.ArtStyles), len(types.Footsteps)
	text, e := loadText(p, host)
	if e != nil {
		return nil, fmt.Errorf("LoadGlobalText: %w", e)
	}
	r.TextKeys, r.TextAdditions = text.Entries(), text.Additions()
	basic, e := readBasicInfos(p, host)
	if e != nil {
		return nil, fmt.Errorf("LoadBasicInfos: %w", e)
	}
	r.Concepts, r.NewConcepts, r.UnitCombats = len(basic.Concepts), len(basic.NewConcepts), len(basic.UnitCombats)
	if e := loadAudio3D(host); e != nil {
		return nil, fmt.Errorf("Audio3D XML: %w", e)
	}
	art, e := readArtDefines(p, host)
	if e != nil {
		return nil, fmt.Errorf("SetGlobalArtDefines: %w", e)
	}
	r.ArtFamilies = art.Families
	if e := loadAudioIDs(host); e != nil {
		return nil, fmt.Errorf("audio script XML: %w", e)
	}
	return text, nil
}

func (r *BootstrapResult) loadPreMenu(p gamecore.Provider, host *services, graphics bool, bindGraphics func(gamecore.Provider) error) error {
	pre, err := readPreMenuGlobals(p, host)
	if err != nil {
		return fmt.Errorf("LoadPreMenuGlobals: %w", err)
	}

	pre.Defines, err = host.convertPostDefines(p)
	if err != nil {
		return fmt.Errorf("SetPostGlobalsGlobalDefines: %w", err)
	}
	r.PreMenu = &pre
	if err := host.selectCursor(p, "CURSOR_DEFAULT"); err != nil {
		return fmt.Errorf("initial interface cursor: %w", err)
	}
	if graphics {
		if err := host.initGraphicsAssets(p); err != nil {
			return fmt.Errorf("graphics asset initialization: %w", err)
		}
		if bindGraphics != nil {
			if err := bindGraphics(p); err != nil {
				return fmt.Errorf("application graphics binding: %w", err)
			}
		}
	}
	if err := host.initFontTags(p); err != nil {
		return fmt.Errorf("original GameFont and translator initialization: %w", err)
	}
	return nil
}

func (r *BootstrapResult) load(p gamecore.Provider, host *services, profile Profile, client BootstrapClient, startAudio func() error) error {
	text, err := r.loadData(p, host)
	if err != nil {
		return err
	}
	if err := startAudio(); err != nil {
		return err
	}
	if profile.PreMenu || profile.PostMenu || profile.Graphics {
		if err := r.loadPreMenu(p, host, profile.Graphics, profile.BindGraphics); err != nil {
			return err
		}
	}
	if profile.Graphics {
		if err := host.initGraphics(p); err != nil {
			return fmt.Errorf("graphics initialization: %w", err)
		}
	}
	if profile.PostMenu {
		post, err := host.enterPostMenu(p)
		if err != nil {
			return fmt.Errorf("post-menu initialization: %w", err)
		}
		r.PostMenu = &post
	}
	if client != nil {
		return client(p, text)
	}
	return nil
}

func CheckApplicationRules(c *assets.Catalog) error {
	s, err := gamecore.Resolve(c)
	if err != nil {
		return err
	}
	if err = s.CheckMenu(); err != nil {
		src := s.Source
		return fmt.Errorf("%s/Assets/%s beside %s: %w", src.Layer, assets.NativeGameCoreName, src.Path, err)
	}
	return nil
}

func localCampaignProvider(c *assets.Catalog, selected *gamecore.Selection) (string, gamecore.ProviderOpener, error) {
	if selected == nil || !selected.Authored() || !filepath.IsAbs(os.Getenv("X5_CAMPAIGN_DIR")) {
		return "", nil, errors.New("local GameCore requires a private campaign")
	}
	current, err := gamecore.Resolve(c)
	if err != nil {
		return "", nil, err
	}
	if !current.Authored() || selected.Native != current.Native || selected.SaveKey != current.SaveKey {
		return "", nil, errors.New("local GameCore changed since campaign startup")
	}
	open, err := current.Campaign()
	return current.Native, open, err
}

func mountedProvider(c *assets.Catalog, fallback string, dataOnly, preflight bool) (string, gamecore.ProviderOpener, error) {
	s, err := gamecore.Resolve(c)
	if err != nil {
		return "", nil, err
	}
	if s.Authored() {
		return "", nil, errors.New("local GameCore is only available to its private campaign")
	}
	src, rules, native := s.Source, s.Rules, s.Native
	if err = gamecore.CheckRules(rules, native, dataOnly, preflight); err != nil {
		return "", nil, fmt.Errorf("%s/Assets/%s beside %s: %w", src.Layer, assets.NativeGameCoreName, src.Path, err)
	}
	if native != "" {
		fallback = native
	}

	open, err := gamecore.RulesDataProvider(rules)
	return fallback, open, err
}
