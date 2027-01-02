//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/script"
	"bonasusx5/internal/window"
)

func menuDialog(w *window.Window, prompt window.FilePrompt, observe bool) (path string, err error) {
	var answered bool
	dialog, err := w.OpenFileDialog(prompt, func(choice string) { path, answered = choice, true })
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, dialog.Close()) }()
	clock := time.NewTicker(time.Second / 60)
	defer clock.Stop()
	for !answered {
		<-clock.C
		closed, e := w.Step()
		if e != nil {
			return "", e
		}
		if err := dialog.Poll(); err != nil {
			return "", err
		}
		if observe && !answered {
			done, e := reportFileControls(dialog)
			if e != nil {
				return "", e
			}
			observe = !done
		}
		if closed {
			return "", window.ErrClosed
		}
	}
	return path, nil
}

func reportFileControls(dialog *window.FileDialog) (bool, error) {
	layout, err := dialog.VisibleControls()
	if err != nil || layout == nil {
		return false, err
	}
	line, err := json.Marshal(layout)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(os.Stderr, "Mapped file chooser controls %s\n", line)
	return true, nil
}

func chooseSavedWorld(w *window.Window, app *menuApplication, loader playLoader, directory string) (*verifiedWorld, error) {
	path, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	root := gfc.UserFolderRoot(path)

	for {
		info, e := os.Stat(path)
		if e == nil && info.IsDir() {
			break
		}
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return nil, e
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil, fmt.Errorf("no directory for saved games at %q", directory)
		}
		path = parent
	}
	listed := make(map[string]*campaignSave)
	prompt, err := menuWorkWithText(w, app.link.textWidths, func(ctx context.Context) (window.FilePrompt, error) {
		var prompt window.FilePrompt
		err := app.call(func(rt *script.Runtime, _ gamecore.Provider, text *gametext.Catalog) error {
			var err error
			prompt, err = filePrompt(rt, text, path, gfc.MenuLoad)
			prompt.Folders = root
			return err
		})
		if err == nil {
			for _, row := range loader.campaignSaves(ctx, prompt.Extension) {
				listed[row.Path] = &row
				prompt.Shortcuts = append(prompt.Shortcuts, row.FileShortcut)
			}
		}
		return prompt, err
	})
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "Load menu file chooser ready: %s\n", path)
	name, err := menuDialog(w, prompt, app.observe)
	if err != nil {
		return nil, err
	}

	if err := app.playMenuSound("AS2D_IF_SCREENSELECT"); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, app.playMenuSound("AS2D_IF_SCREENBACK")
	}
	var verified *verifiedWorld
	var failure error
	_, err = menuWork(w, func(ctx context.Context) (struct{}, error) {
		verified, failure = loader.prepareSelection(ctx, name, listed[name])
		return struct{}{}, nil
	})
	if err != nil {
		if verified != nil {
			verified.file.Close()
		}
		return nil, err
	}
	if failure != nil {
		fmt.Fprintln(os.Stderr, failure)
		_, err = menuDialog(w, window.FilePrompt{Message: failure.Error(), Text: prompt.Text, Styles: prompt.Styles}, false)
		return nil, err
	}
	return verified, nil
}

func menuSaveDirectory(f *flag.FlagSet, personal, defaultSaves string) (string, error) {
	if personal == "" || flagSetExplicitly(f, "saves-dir") {
		return defaultSaves, nil
	}
	selected, e := assets.PersonalSinglePlayerSaves(personal)
	if errors.Is(e, os.ErrNotExist) {
		return defaultSaves, nil
	}
	return selected, e
}
