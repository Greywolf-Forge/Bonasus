// SPDX-License-Identifier: MIT

package corepackage

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"time"

	"bonasusx5/internal/assets"
)

var notice = regexp.MustCompile(`^Notices/[A-Za-z0-9][A-Za-z0-9._ ()-]*\.(md|txt|rtf)$`)

func (b Build) directory() string {
	return filepath.Join(b.DLL, runtime.GOOS+"-"+runtime.GOARCH, b.Image)
}

func (b Build) Library(home string) (string, error) {
	if !filepath.IsAbs(home) || !b.valid() {
		return "", errors.New("invalid GameCore storage or profile")
	}
	return filepath.Join(home, b.directory(), assets.PackagedGameCoreName), nil
}

func (i *Index) Install(ctx context.Context, home string, b Build) error {
	return i.InstallVersion(ctx, home, b, b.Image)
}

func (i *Index) InstallVersion(ctx context.Context, home string, base Build, image string) error {
	b := Build{ID: base.ID, DLL: base.DLL, Image: image}
	if _, err := b.Library(home); err != nil {
		return err
	}
	m, a, ok := i.findApproved(base, image)
	if !ok {
		return errors.New("no compatible GameCore package")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	address := downloadURL + a.Release + "/" + b.ID + "-" + a.OS + "-" + a.Arch + ".zip"
	data, err := get(ctx, address, a.Size)
	if err != nil {
		return err
	}
	if int64(len(data)) != a.Size || checksum(data) != a.SHA {
		return errors.New("GameCore archive checksum or size mismatch")
	}
	lib, err := verify(data, m)
	if err != nil {
		return err
	}
	return b.store(ctx, home, data, lib, a)
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readMember(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 == 0 || f.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("invalid GameCore ZIP entry size")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if uint64(len(b)) != f.UncompressedSize64 {
		return nil, errors.New("truncated GameCore ZIP entry")
	}
	return b, nil
}

func verify(data []byte, want manifest) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(z.File) < 3 || len(z.File) > 64 {
		return nil, errors.New("unexpected GameCore ZIP entry count")
	}
	var got manifest
	var lib []byte
	seen := make(map[string]bool)
	for _, f := range z.File {
		key := strings.ToLower(f.Name)
		if !f.Mode().IsRegular() || seen[key] || f.Flags&1 != 0 {
			return nil, errors.New("invalid or duplicate GameCore ZIP entry")
		}
		seen[key] = true
		switch f.Name {
		case "GameCore.json":
			b, err := readMember(f, maxIndex)
			if err != nil {
				return nil, err
			}
			if err = decode(b, &got); err != nil {
				return nil, errors.New("invalid GameCore manifest")
			}
		case "Assets/" + assets.PackagedGameCoreName:
			lib, err = readMember(f, maxPackage)
			if err != nil {
				return nil, err
			}
		default:
			if !notice.MatchString(f.Name) {
				return nil, errors.New("unexpected GameCore ZIP entry")
			}
			if _, err = readMember(f, maxIndex); err != nil {
				return nil, err
			}
		}
	}
	if !reflect.DeepEqual(got, want) || len(lib) == 0 || checksum(lib) != want.Image {
		return nil, errors.New("GameCore manifest or library checksum mismatch")
	}
	return lib, nil
}

func (b Build) store(ctx context.Context, home string, data, lib []byte, a archive) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	dir := b.directory()
	if err = root.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	info, err := root.Lstat(dir)
	repair := err == nil
	if repair {
		if !info.IsDir() {
			return fmt.Errorf("invalid GameCore directory for %s", b.ID)
		}
		if _, err = root.Lstat(filepath.Join(dir, assets.PackagedGameCoreName)); err == nil {
			return fmt.Errorf("GameCore %s already exists", b.ID)
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	tmp, err := os.MkdirTemp(home, ".install-")
	if err != nil {
		return err
	}
	stage := filepath.Base(tmp)
	defer root.RemoveAll(stage)
	receipt, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err = root.WriteFile(filepath.Join(stage, "release.json"), receipt, 0600); err != nil {
		return err
	}
	if err = root.WriteFile(filepath.Join(stage, "package.zip"), data, 0600); err != nil {
		return err
	}
	if err = root.WriteFile(filepath.Join(stage, assets.PackagedGameCoreName), lib, 0600); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if !repair {
		return root.Rename(stage, dir)
	}

	for _, name := range []string{"release.json", "package.zip", assets.PackagedGameCoreName} {
		dest := filepath.Join(dir, name)
		if name != assets.PackagedGameCoreName {
			info, err := root.Lstat(dest)
			if err == nil {
				if !info.Mode().IsRegular() {
					return fmt.Errorf("invalid GameCore file %s", name)
				}
				continue
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		if err = root.Link(filepath.Join(stage, name), dest); err != nil {
			return err
		}
	}
	return nil
}
