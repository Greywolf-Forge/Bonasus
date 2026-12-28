//go:build bts319 && libgodot && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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

func playerCore(root, adjacent string, check bool) (string, error) {
	home := os.Getenv("X5_GAMECORE_HOME")
	path, err := gamecore.PlayerStock(adjacent, home)
	if err != nil || path != "" {
		return path, err
	}
	if check {
		return "", fmt.Errorf("BTS 3.19 GameCore is missing. Start Bonasus to download it or install the bts319 package manually at %s", adjacent)
	}
	c, err := assets.MountInstallation(root, "")
	if err != nil {
		return "", err
	}
	pkg, err := gamecore.StockDownload(c)
	if err = errors.Join(err, c.Close()); err != nil {
		return "", err
	}
	return "", offerPlayerCore(pkg, home)
}

func offerPlayerCore(pkg corepackage.Build, home string) error {
	page := corePrompt(pkg, home, polishDesktop())
	cfg := window.Config{Backend: window.RendererCompatibility, FailurePolicy: window.Strict,
		Library: os.Getenv("X5_LIBGODOT"), Width: 600, Height: 300, ViewportWidth: 600, ViewportHeight: 300}
	accepted := false
	err := withPresentationScene(cfg, func(w *window.Window) error {
		choice, e := w.Choose(page)
		if e == window.ErrClosed {
			return nil
		}
		accepted = choice == 0 && e == nil
		return e
	})
	if err != nil || !accepted {
		return err
	}

	return platform.Replace(os.Args, hostenv.Child(), nil)
}

func corePrompt(pkg corepackage.Build, home string, pl bool) window.ChoicePage {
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
	a := &window.StartupAction{
		Product: "Bonasus", Target: "BTS 3.19   /   " + target,
		Detail: lang("The game files stay untouched. You can play offline afterwards.", "Pliki gry pozostaną bez zmian. Potem możesz grać offline."),
		Busy:   lang("Downloading and verifying GameCore", "Pobieranie i sprawdzanie GameCore"),
		Retry:  lang("Try again", "Spróbuj ponownie"),
	}
	a.Run = func(ctx context.Context) string {
		index, err := corepackage.Fetch(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "GameCore index:", err)
			return lang("Could not check the catalog. Check your connection and try again.", "Nie udało się sprawdzić katalogu. Sprawdź połączenie z siecią.")
		}
		if !index.Available(pkg) {
			return lang("No compatible package in this catalog. Check your Bonasus version.", "Brak zgodnej biblioteki w katalogu. Sprawdź wersję Bonasusa.")
		}
		if err = index.Install(ctx, home, pkg); err != nil {
			fmt.Fprintln(os.Stderr, "GameCore install:", err)
			return lang("Could not install GameCore. Try again or install the ZIP manually.", "Instalacja nie powiodła się. Ponów próbę lub zainstaluj ZIP ręcznie.")
		}
		fmt.Fprintln(os.Stderr, "Installed GameCore", pkg.ID, runtime.GOOS, runtime.GOARCH)
		return ""
	}
	return window.ChoicePage{
		Startup: a, Title: lang("Download the missing GameCore?", "Pobrać brakujący GameCore?"),
		Message: lang("Bonasus needs the BTS 3.19 rules library to start.\nDownload it from Greywolf-Forge/Bonasus-Gamecores on GitHub?", "Biblioteka z regułami BTS 3.19 jest potrzebna do gry.\nPobrać ją z GitHuba (Greywolf-Forge/Bonasus-Gamecores)?"),
		Accept:  lang("Download and play", "Pobierz i graj"), Back: lang("Cancel", "Anuluj"),
	}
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
	if seeded {

		host, err := os.Executable()
		if err != nil {
			return err
		}
		return platform.Replace(append([]string{host, "play"}, play...), hostenv.Child(), nil)
	}
	return runPlay(play, out)
}
