//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/save"
)

type campaignSave struct {
	gfc.FileShortcut
	base, mod, key, relative string
}

func (o playLoader) campaignSaveKey(mod string) (string, error) {
	c, err := mountPlayCatalog(o.installation, mod, "", "", "")
	if err != nil {
		return "", err
	}
	selection, err := gamecore.Resolve(c)
	if err == nil && !gamecore.IsolatedCampaign(selection.Rules) && !c.InstalledModSettings() {
		err = errors.New("profile has no private campaign")
	}
	if err == nil {
		err = selection.CheckMenu()
	}
	return selection.SaveKey, errors.Join(err, c.Close())
}

func (s campaignSave) openDirectory() (*os.Root, error) {
	root, err := os.OpenRoot(s.base)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{s.mod, s.key, "Documents", "My Games", "Beyond the Sword", "Saves", "single"} {
		info, err := root.Lstat(name)
		if err == nil && !info.IsDir() {
			err = fmt.Errorf("invalid campaign directory %q", name)
		}
		if err != nil {
			root.Close()
			return nil, err
		}
		next, err := root.OpenRoot(name)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func (s campaignSave) open(root *os.Root) (*os.File, error) {
	f, err := root.OpenFile(s.relative, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!os.SameFile(info, s.Info) || info.Size() != s.Info.Size() || info.ModTime() != s.Info.ModTime()) {
		err = errors.New("campaign save changed since listing")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s campaignSave) checkHeader(root *os.Root) error {
	f, err := s.open(root)
	if err != nil {
		return err
	}
	defer f.Close()

	for n := int64(4096); ; n *= 2 {
		size := min(n, s.Info.Size())
		b, err := io.ReadAll(io.NewSectionReader(f, 0, size))
		if err != nil {
			return err
		}
		header, err := save.ReadHeader(b)
		if errors.Is(err, io.ErrUnexpectedEOF) && int64(len(b)) == n && size < s.Info.Size() {
			continue
		}
		if err != nil {
			return err
		}
		mod, err := savedProfile(header)
		if err == nil && !strings.EqualFold(mod, s.mod) {
			err = fmt.Errorf("save requires %q outside its campaign profile", mod)
		}
		return err
	}
}

func (s campaignSave) list(ctx context.Context, ext string, budget int64) ([]campaignSave, error) {
	root, err := s.openDirectory()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var rows []campaignSave
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ext) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > budget {
			return nil
		}
		row := s
		row.Info, row.relative = info, filepath.FromSlash(name)
		if err := row.checkHeader(root); err != nil {
			fmt.Fprintf(os.Stderr, "Campaign save %q in %q: %v\n", name, s.mod, err)
			return nil
		}
		row.Path = filepath.Join(root.Name(), row.relative)
		row.Label = "[" + s.mod + "] " + name
		rows = append(rows, row)
		return nil
	})
	return rows, err
}

func (o playLoader) campaignSaves(ctx context.Context, ext string) []campaignSave {
	base := os.Getenv("X5_CAMPAIGN_DATA_ROOT")
	if campaignRun == nil || o.mod != "" || os.Getenv("X5_CAMPAIGN_DIR") != "" || !filepath.IsAbs(base) {
		return nil
	}
	profiles, err := os.ReadDir(base)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(profiles) == 0 {
		return nil
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Campaign profiles:", err)
		return nil
	}
	mods, err := assets.ListMods(o.installation, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Installed mods:", err)
		return nil
	}
	var result []campaignSave
	for _, mod := range mods {
		for _, profile := range profiles {
			if !profile.IsDir() || !strings.EqualFold(mod, profile.Name()) || ctx.Err() != nil {
				continue
			}
			key, err := o.campaignSaveKey(mod)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Campaign profile %q: %v\n", mod, err)
				continue
			}
			s := campaignSave{base: base, mod: profile.Name(), key: key}
			rows, err := s.list(ctx, ext, o.fileBudget)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(os.Stderr, "Campaign saves for %q: %v\n", mod, err)
			}
			result = append(result, rows...)
		}
	}
	return result
}

func (o playLoader) selectedSnapshot(path string, listed *campaignSave) ([]byte, os.FileInfo, error) {
	if listed == nil {
		return snapshotSave(path, o.fileBudget)
	}
	key, err := o.campaignSaveKey(listed.mod)
	if err != nil {
		return nil, nil, err
	}
	if key != listed.key || path != listed.Path {
		return nil, nil, errors.New("campaign profile changed since listing")
	}
	root, err := listed.openDirectory()
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	f, err := listed.open(root)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	return snapshotFile(f, o.fileBudget)
}
