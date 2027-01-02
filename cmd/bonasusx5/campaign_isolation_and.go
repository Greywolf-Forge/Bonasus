//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/hostenv"
)

var campaignWritable = [...]string{"UserSettings", "Autolog"}

var errCampaignCanceled = errors.New("mod launch canceled")

type campaignWorkspace struct {
	dir, home, root, bts, mod, exe, input, profile string
	graphical                                      bool
	data                                           *campaignData
}

func (entry campaignEntry) launchCampaign(fs *flag.FlagSet, out io.Writer, root, mod, saveKey, input string, snapshot []byte, work, dest string, graphical bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	if (input == "") != (len(snapshot) == 0) {
		return errors.New("campaign input and snapshot disagree")
	}
	work, err = filepath.Abs(work)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(work, 0700); err != nil {
		return err
	}
	var output *os.Root
	base := filepath.Base(dest)
	if dest != "" {
		output, err = os.OpenRoot(filepath.Dir(dest))
		if err != nil {
			return err
		}
		defer output.Close()
		if _, err := output.Lstat(base); err == nil {
			return &os.PathError{Op: "create", Path: dest, Err: os.ErrExist}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	dir := work
	if entry.statistics == nil {
		dir, err = os.MkdirTemp(work, "campaign-")
		if err != nil {
			return err
		}
	}
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		return err
	}
	bts, err := campaignDirectory(filepath.Join(root, "Beyond the Sword"))
	if err != nil {
		return err
	}
	var profile string
	if graphical {
		profile, err = campaignDataDirectory(os.Getenv("X5_CAMPAIGN_DATA_ROOT"), mod, saveKey)
		if err != nil {
			return err
		}
		data := profile
		if data == "" {
			data = dir
		}
		fmt.Fprintln(out, "campaign saves", filepath.Join(data, "Documents", "My Games", "Beyond the Sword", "Saves", "single"))
	}
	mounts, err := campaignDataMounts(filepath.Join(bts, "Mods", mod), mod, dir, profile)
	if err != nil {
		return err
	}

	if input != "" {
		inbox := filepath.Join(dir, "input")
		if err := os.Mkdir(inbox, 0700); err != nil {
			return err
		}
		defer os.Remove(inbox)
		input = filepath.Join(inbox, filepath.Base(input))
	}
	args := []string{fs.Name(), "--civ4", root, "--work", dir}
	if fs.Lookup("start-mod").Value.String() != "" {
		args = append(args, "--start-mod", mod)
	} else if input == "" {
		args = append(args, "--menu-mod", mod)
	} else {
		args = append(args, "--file", input)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "civ4", "file", "menu-mod", "start-mod", "work", "save":
		default:
			args = append(args, "--"+f.Name+"="+f.Value.String())
		}
	})
	staged := filepath.Join(dir, "result.CivBeyondSwordSave")
	if dest != "" {
		args = append(args, "--save", staged)
	}
	env := append(hostenv.Child(), "X5_CAMPAIGN_DIR="+dir, "X5_CIV4_ROOT="+root, "X5_GAMECORE=",
		"X5_CAMPAIGN_SAVE_KEY="+saveKey,
		"HOME="+home, "TMPDIR="+dir, "XDG_CONFIG_HOME="+home+"/.config",
		"XDG_DATA_HOME="+home+"/.local/share", "XDG_CACHE_HOME="+home+"/.cache")
	if graphical {
		if core := fs.Lookup("gamecore"); core != nil {
			env = append(env, "X5_MENU_STOCK="+core.Value.String())
		}
	}

	if graphical && os.Getenv("X5_COLONIZATION_ROOT") == "" {
		waterRoot, err := colonizationRoot(root, "")
		if err != nil {
			return err
		}
		if waterRoot != "" {
			env = append(env, "X5_COLONIZATION_ROOT="+waterRoot)
		}
	}
	w := campaignWorkspace{dir: dir, home: home, root: root, bts: bts, mod: mod, exe: exe, input: input,
		profile: profile, graphical: graphical, data: mounts}
	if err := w.run(args, env, snapshot, out); err != nil {
		if errors.Is(err, errCampaignCanceled) {
			return nil
		}
		return fmt.Errorf("campaign in %s: %w", dir, err)
	}

	if dest != "" {
		f, err := os.Open(staged)
		if err != nil {
			return err
		}
		if err := errors.Join(publishCampaignFile(output, base, f), f.Close()); err != nil {
			return err
		}
		fmt.Fprintf(out, "published %q\n", dest)
		if err := os.Remove(staged); err != nil {
			return err
		}
	}
	if entry.frameOutput != nil {
		if err := publishFrameProfiles(dir, entry.frameOutput); err != nil {
			return fmt.Errorf("publish campaign frame profiles from %s: %w", dir, err)
		}
	}
	if dest == "" && graphical {
		return readMenuRequest(dir)
	}
	return nil
}

func publishCampaignFile(output *os.Root, base string, f *os.File) error {
	return atomicfile.Stage(output, base, func(dst *os.File) error {
		_, err := io.Copy(dst, f)
		return err
	}, func(name string) error { return output.Link(name, base) })
}

func publishFrameProfiles(dir string, output *os.Root) error {
	source, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Lstat("profile")
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("campaign profile is not a directory")
	}
	entries, err := fs.ReadDir(source.FS(), "profile")
	if err != nil {
		return err
	}
	for _, item := range entries {
		name := item.Name()
		if ok, _ := filepath.Match("world-*.json", name); !ok {
			continue
		}
		stat, err := item.Info()
		if err != nil {
			return err
		}
		if !stat.Mode().IsRegular() {
			return fmt.Errorf("expected a regular frame profile %q", name)
		}
		file, err := source.Open(filepath.Join("profile", name))
		if err != nil {
			return err
		}
		if err := errors.Join(publishCampaignFile(output, name, file), file.Close()); err != nil {
			return err
		}
	}
	return nil
}
