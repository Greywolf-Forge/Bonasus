// SPDX-License-Identifier: MIT

package playerupdate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func Run(ctx context.Context, runtimeDir, launcher, current string, start func() error) error {
	current = strings.TrimPrefix(current, "v")
	if _, ok := parse(current); !ok {
		return start()
	}
	before, err := os.Lstat(launcher)
	if err != nil {
		return err
	}
	dir := Directory(runtimeDir)
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err = start(); err != nil {
		return err
	}
	if err = apply(ctx, dir, launcher, current, before); err != nil {
		return fmt.Errorf("Bonasus update failed. Check the installation folder or download the public release manually. %w", err)
	}
	return nil
}

func apply(ctx context.Context, dir, launcher, current string, before fs.FileInfo) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	request, err := readRegular(root, "ready", 256)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	release, err := Latest(ctx, current)
	if err != nil {
		return err
	}
	if release == nil || string(request) != fmt.Sprintln(release.Version, release.archive.Digest) {
		return ErrIntegrity
	}
	data, err := readRegular(root, "archive", release.Size)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if !release.archive.matches(sum[:], int64(len(data))) {
		return ErrIntegrity
	}
	return install(ctx, launcher, current, before, data)
}

func install(ctx context.Context, launcher, current string, before fs.FileInfo, data []byte) error {
	if _, ok := parse(current); !ok || !filepath.IsAbs(launcher) || !before.Mode().IsRegular() || !ownedPlayer(before) {
		return errors.New("invalid portable launcher")
	}
	f, err := os.CreateTemp(filepath.Dir(launcher), ".Bonasus-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = unpack(data, runtime.GOOS, f); err == nil {
		if err = f.Chmod(before.Mode().Perm()&0755 | 0700); err == nil {
			err = f.Sync()
		}
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	active, err := os.Lstat(launcher)
	if err != nil {
		return err
	}
	if !os.SameFile(before, active) || active.Size() != before.Size() || !active.ModTime().Equal(before.ModTime()) || active.Mode() != before.Mode() || !ownedPlayer(active) {
		return errors.New("launcher changed during play")
	}

	backup := launcher + "." + current + ".bak"
	if err = replace(launcher, tmp, backup); err != nil {
		return fmt.Errorf("cannot replace Bonasus (backup %s): %w", backup, err)
	}
	return nil
}
