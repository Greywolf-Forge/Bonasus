//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

func modChoices(names []string, active, title string, l menuLabels) window.ChoicePage {
	page := window.ChoicePage{Title: title, Back: l.Back, Accept: l.Next,
		Rows: []window.ChoiceRow{{Label: l.None, Title: l.None}}}
	for _, name := range names {
		if strings.EqualFold(name, active) {
			page.Selected = len(page.Rows)
		}
		page.Rows = append(page.Rows, window.ChoiceRow{Label: name, Title: name, Value: name})
	}
	return page
}

func needsIsolatedPlayer(c *assets.Catalog) (bool, error) {
	if campaignRun == nil || c.ModName() == "" || os.Getenv("X5_CAMPAIGN_DIR") != "" {
		return false, nil
	}
	_, rules, _, err := gamecore.MountedFiles(c)
	if err != nil {
		return false, err
	}
	return gamecore.IsolatedCampaign(rules) || c.InstalledModSettings(), nil
}

func checkModSelection(loader playLoader, personal, name string) error {
	c, e := mountPlayCatalog(loader.installation, name, loader.ini, personal, loader.documentsDirectory())
	if e != nil {
		return e
	}
	e = session.CheckApplicationRules(c)
	if e == nil {
		_, e = needsIsolatedPlayer(c)
	}
	return errors.Join(e, c.Close())
}

func configuredMod(loader playLoader, personal string) string {
	name, err := assets.ConfiguredMod(loader.ini)
	if err == nil && name != "" {
		err = checkConfiguredMod(loader, personal, name)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "CivilizationIV.ini: the Mod setting was not used: %v\n", err)
		return ""
	}
	return name
}

func checkConfiguredMod(loader playLoader, personal, name string) (err error) {
	c, err := mountPlayCatalog(loader.installation, name, loader.ini, personal, loader.documentsDirectory())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	if err = session.CheckApplicationRules(c); err != nil {
		return err
	}
	s, err := gamecore.PlayerSelection(c, os.Stderr)
	if err != nil {
		return err
	}
	s.Native = gamecore.ApplicationImage(s.Rules, s.Native, loader.provider)
	return s.CheckMenu()
}

func runIsolatedPlayer(loader playLoader, catalog *assets.Catalog, profile string, cfg window.Config, language int32, snapshot []byte, start *campaignStart, out io.Writer) error {
	f := loader.flags
	work := f.Lookup("presentation-diagnostics-dir").Value.String()
	if work == "" {
		var err error
		work, err = os.MkdirTemp("", "bonasusx5-menu-")
		if err != nil {
			return err
		}
	}
	if profile == "" {
		return errors.New("missing initial profile for isolated player")
	}
	seed, err := filepath.Abs(profile)
	if err != nil {
		return err
	}
	core, err := filepath.Abs(loader.provider)
	if err != nil {
		return err
	}
	vpW, vpH := cfg.ViewportWidth, cfg.ViewportHeight
	if vpW <= 0 || vpH <= 0 {
		vpW, vpH = cfg.Width, cfg.Height
	}
	args := []string{"sdk-campaign", "--window",
		"--bandwidth", catalog.Bandwidth(), fmt.Sprintf("--initial-audio=%t", catalog.AudioEnabled()),
		"--civ4", loader.installation, "--work", work, "--profile-file", seed, "--gamecore", core,
		"--width", fmt.Sprint(vpW), "--height", fmt.Sprint(vpH),
		"--window-hold", f.Lookup("window-hold").Value.String()}
	args = appendPlayerOverrides(args, f)
	args = appendCampaignPreferences(args, catalog, cfg.Fullscreen)
	switch {
	case snapshot != nil:
		args = append(args, "--file", f.Lookup("load").Value.String())
	case start != nil:
		args = append(args, "--start-mod", start.mod)
		args = append(args, start.playArgs()...)
	default:
		args = append(args, "--menu", "--menu-mod", catalog.ModName())
	}
	if (snapshot != nil || start != nil) && loader.saveOnExit != "" {
		args = append(args, "--save", loader.saveOnExit)
	}
	if f.Lookup("uncapped").Value.String() == "true" {
		args = append(args, "--uncapped")
	}
	if cfg.DisableVSync {
		args = append(args, "--no-vsync")
	}
	entry := campaignEntry{snapshot: snapshot}
	if dir := f.Lookup("frame-profile-dir").Value.String(); dir != "" {
		entry.frameOutput, err = os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer entry.frameOutput.Close()
		args = loader.frames.appendArgs(args)
	}
	entry.returnMenu = func(target, choice string) error {
		if err := checkModSelection(loader, f.Lookup("personal-dir").Value.String(), target); err != nil {
			return err
		}
		return &menuProfileChange{args: menuPlayArgs(f, language, target), mod: target, choice: choice}
	}
	return campaignRun(args, out, entry)
}

func localConsentPage(skin *window.MainStart, a gamecore.AuthorBuild, labels menuLabels) window.ChoicePage {
	digest := func(s string) string { return s[:32] + "\n" + s[32:] }
	detail := labels.ui.Text("CORE_TRUST_NOTICE") + "\n\nGameCore · SHA-256\n" + digest(a.Image()) +
		"\n\n" + a.Adapter() + " · SHA-256\n" + digest(a.AdapterPin())
	return window.ChoicePage{MapSelector: skin, MapDescription: true, Title: labels.ui.Text("CORE_LOCAL"),
		Back: labels.Back, Accept: labels.Next, Rows: []window.ChoiceRow{
			{Label: labels.Cancel, Title: a.Label(), Detail: detail},
			{Label: labels.ui.Text("CORE_TRUST"), Title: a.Label(), Detail: detail},
		}}
}

func (m *modDownloads) useAuthor(w *window.Window, skin *window.MainStart, i int, a gamecore.AuthorBuild, l menuLabels) error {
	row := &m.rows[i]
	if row.AuthorKey == a.Key() {
		row.chosen = true
		return nil
	}
	if !a.Approved() {
		choice, err := w.Choose(localConsentPage(skin, a, l))
		if err != nil || choice != 1 {
			return err
		}
	}
	rules := row.rules
	options, err := menuWork(w, func(ctx context.Context) (gamecore.MenuOptions, error) {
		if err := a.Activate(ctx, rules); err != nil {
			return gamecore.MenuOptions{}, err
		}
		return gamecore.InspectMenu(rules, "", false)
	})
	if err != nil {
		_, e := w.Choose(window.ChoicePage{MenuPanel: skin, Title: rules.Name, Back: l.Back, Message: err.Error()})
		return e
	}
	row.MenuOptions, row.chosen, row.failed = options, true, ""
	m.refresh()
	return nil
}

func chooseMod(w *window.Window, skin *window.MainStart, loader playLoader, c *assets.Catalog, personal, title string, l menuLabels) (target string, accepted bool, err error) {
	active, executable := c.ModName(), c.ApplicationExecutable() != ""
	rows, e := menuWork(w, func(ctx context.Context) ([]modLibrary, error) {
		return inspectModLibraries(ctx, loader, personal, executable)
	})
	if e != nil {
		return "", false, e
	}
	names := make([]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		names = append(names, row.rules.Name)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	packages := modDownloads{ctx: ctx, rows: rows, ui: l.ui}
	page := skin.ModSelector(modChoices(names, active, title, l))
	page.Badges = packages.open()
	trace := loader.flags.Lookup("window-hold").Value.String() != "0s"
	for {
		i, e := chooseMap(w, page, trace)
		if e != nil || i < 0 {
			return "", false, e
		}
		if packages.picking {
			packages.picking = false
			versions := packages.versionPage(i, l)
			versions.MapSelector, versions.MapDescription = skin, true
			v, e := chooseMap(w, versions, trace)
			if e != nil {
				return "", false, e
			}
			if first := len(packages.rows[i].versions); v >= first {
				a := packages.rows[i].Authors[v-first]
				if e := packages.useAuthor(w, skin, i, a, l); e != nil {
					return "", false, e
				}
			} else if v >= 0 {
				packages.use(i, versions.Rows[v].Value)
			}
			page.Selected = i
			continue
		}
		row := page.Rows[i]
		if problem := packages.rows[i].err; problem != nil {
			if _, e := w.Choose(window.ChoicePage{MenuPanel: skin, Title: row.Label, Back: l.Back, Message: problem.Error()}); e != nil {
				return "", false, e
			}
			page.Selected = i
			continue
		}

		if strings.EqualFold(row.Value, active) {
			return active, true, nil
		}

		failure, e := menuWork(w, func(context.Context) (error, error) { return checkModSelection(loader, personal, row.Value), nil })
		if e != nil {
			return "", false, e
		}
		if failure == nil {
			return row.Value, true, nil
		}
		if _, e = w.Choose(window.ChoicePage{MenuPanel: skin, Title: row.Label, Back: l.Back, Message: failure.Error()}); e != nil {
			return "", false, e
		}
		page.Selected = i
	}
}
