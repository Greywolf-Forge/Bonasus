//go:build bts319 && libgodot && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/corepackage"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

const coreOfferDone = "X5_CORE_OFFER_DONE"

func playerCore(root, adjacent string, check bool) (string, error) {
	home := os.Getenv("X5_GAMECORE_HOME")
	path, err := gamecore.PlayerStock(adjacent, home)
	if err != nil {
		return "", err
	}
	if check || hostenv.Offline() || os.Getenv(coreOfferDone) == "1" {
		if path == "" {
			return "", fmt.Errorf("BTS 3.19 GameCore is missing. Start Bonasus to download it or install the bts319 package manually at %s", adjacent)
		}
		return path, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	plan, err := missingPlayerCores(root, filepath.Dir(exe), home, path)
	if err != nil {
		return "", err
	}
	if len(plan) == 0 {
		return path, nil
	}
	return "", offerPlayerCore(plan, home, path != "")
}

func missingPlayerCores(root, player, home, stock string) ([]gamecore.ScenarioCore, error) {
	var plan []gamecore.ScenarioCore
	if stock == "" {
		c, err := assets.MountInstallation(root, "")
		if err != nil {
			return nil, err
		}
		pkg, err := gamecore.StockDownload(c)
		if err = errors.Join(err, c.Close()); err != nil {
			return nil, err
		}
		plan = append(plan, gamecore.ScenarioCore{Name: "BTS 3.19", Build: pkg})
	}
	scenarios, err := gamecore.ScenarioDownloads(context.Background(), root, player, home)
	if err != nil {
		fmt.Fprintln(os.Stderr, "BTS scenario libraries:", err)
	}
	return append(plan, scenarios...), nil
}

func offerPlayerCore(plan []gamecore.ScenarioCore, home string, playable bool) error {
	page := corePrompt(plan, home, playable, polishDesktop())
	cfg := window.Config{Backend: window.RendererCompatibility, FailurePolicy: window.Strict,
		Library: os.Getenv("X5_LIBGODOT"), Width: 600, Height: 300, ViewportWidth: 600, ViewportHeight: 300}
	proceed := false
	err := withPresentationScene(cfg, func(w *window.Window) error {
		choice, e := w.Choose(page)
		if e == window.ErrClosed {
			return nil
		}
		proceed = e == nil && (choice == 0 || playable)
		return e
	})
	if err != nil || !proceed {
		return err
	}
	return platform.Replace(os.Args, append(hostenv.Child(), coreOfferDone+"=1"), nil)
}

func corePrompt(plan []gamecore.ScenarioCore, home string, playable, pl bool) window.ChoicePage {
	lang := func(en, polish string) string {
		if pl {
			return polish
		}
		return en
	}
	target := currentBuild().target
	if t, _, ok := strings.Cut(target, " · "); ok {
		target = t
	}
	names := make([]string, len(plan))
	for i, pkg := range plan {
		names[i] = pkg.Name
	}
	a := &window.StartupAction{
		Product: "Bonasus", Target: "BTS 3.19   /   " + target,
		Detail: lang("The game files stay untouched. You can play offline afterwards.", "Pliki gry pozostaną bez zmian. Potem możesz grać offline."),
		Busy:   lang("Downloading and verifying GameCore", "Pobieranie i sprawdzanie GameCore"),
		Retry:  lang("Try again", "Spróbuj ponownie"),
	}
	remaining := plan
	a.Run = func(ctx context.Context) string {
		index, err := corepackage.Fetch(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "GameCore index:", err)
			return lang("Could not check the catalog. Check your connection and try again.", "Nie udało się sprawdzić katalogu. Sprawdź połączenie z siecią.")
		}
		for len(remaining) > 0 {
			pkg := remaining[0]
			if !index.Available(pkg.Build) {
				return pkg.Name + "\n" + lang("No compatible package. Check your Bonasus version.", "Brak zgodnej biblioteki. Sprawdź wersję Bonasusa.")
			}
			if err = index.Install(ctx, home, pkg.Build); err != nil {
				fmt.Fprintln(os.Stderr, "GameCore install:", pkg.ID, err)
				return pkg.Name + "\n" + lang("Install failed. Retry or install the ZIP manually.", "Instalacja nie powiodła się. Ponów próbę lub zainstaluj ZIP ręcznie.")
			}
			fmt.Fprintln(os.Stderr, "Installed GameCore", pkg.ID, runtime.GOOS, runtime.GOARCH)
			remaining = remaining[1:]
		}
		return ""
	}
	back := lang("Cancel", "Anuluj")
	if playable {
		back = lang("Skip", "Pomiń")
	}
	return window.ChoicePage{
		Startup: a, Title: lang("Download missing GameCore libraries?", "Pobrać brakujące biblioteki GameCore?"),
		Message: strings.Join(names, " · ") + "\n" + lang("From Greywolf-Forge/Bonasus-Gamecores on GitHub.", "Z repozytorium Greywolf-Forge/Bonasus-Gamecores na GitHubie."),
		Accept:  lang("Download and play", "Pobierz i graj"), Back: back,
	}
}

func installedPlayerArgs(args []string) []string {
	return append([]string{"--sdk-graphics", "--failure-policy", window.Degrade.String()}, args...)
}

func firstPlay(civ, core string, prepare func(func() ([]byte, error)) error, play []string, out io.Writer) error {
	seeded := false
	err := prepare(func() ([]byte, error) {
		c, err := assets.MountInstallation(civ, "")
		if err != nil {
			return nil, err
		}
		pfl, err := session.InitialUserProfile(core, c)
		seeded = err == nil
		return pfl, errors.Join(err, c.Close())
	})
	if err != nil {
		return err
	}
	play = installedPlayerArgs(play)
	if seeded {

		host, err := os.Executable()
		if err != nil {
			return err
		}
		return platform.Replace(append([]string{host, "play"}, play...), hostenv.Child(), nil)
	}
	return runPlay(play, out)
}
