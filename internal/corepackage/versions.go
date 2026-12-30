// SPDX-License-Identifier: MIT

package corepackage

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
)

const releaseKey = "dc788fa06d55139e41819f1a5a7dd71e002bf89355e6a20aeea3f6c3813bba70"

type Version struct {
	Build
	Release string
}

func (v Version) Number() int {
	n, _ := strconv.Atoi(strings.TrimPrefix(v.Release, "gc-"))
	return n
}

func (a archive) approval(base Build) []byte {
	return []byte(strings.Join([]string{
		"Bonasus GameCore v1", base.ID, base.DLL, base.Image, a.OS, a.Arch,
		a.Release, a.Image, a.SHA, strconv.FormatInt(a.Size, 10), "",
	}, "\n"))
}

func (a archive) approved(base Build, publicKey string) bool {
	if !base.valid() || a.OS != runtime.GOOS || a.Arch != runtime.GOARCH ||
		!releaseID.MatchString(a.Release) || !digest(a.Image) || !digest(a.SHA) ||
		a.Size <= 0 || a.Size > maxPackage {
		return false
	}
	if a.Image == base.Image {
		return true
	}
	key, err := hex.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	sig, err := hex.DecodeString(a.Signature)
	return err == nil && ed25519.Verify(key, a.approval(base), sig)
}

func (i *Index) Versions(base Build) []Version {
	return i.versions(base, releaseKey)
}

func (i *Index) versions(base Build, key string) []Version {
	p, ok := i.profiles[base.DLL]
	if !ok || p.ID != base.ID || p.ABI != adapterABI {
		return nil
	}
	first := make(map[string]Version)
	for _, a := range p.Packages {
		if !a.approved(base, key) {
			continue
		}
		v := Version{Build: Build{ID: base.ID, DLL: base.DLL, Image: a.Image}, Release: a.Release}
		if old, ok := first[v.Image]; !ok || v.Number() < old.Number() {
			first[v.Image] = v
		}
	}
	var out []Version
	for _, v := range first {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Version) int { return b.Number() - a.Number() })
	return out
}

func readLocal(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return nil, fmt.Errorf("invalid GameCore record %q", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	if err == nil && int64(len(data)) != info.Size() {
		err = errors.New("changed GameCore record")
	}
	return data, err
}

func (b Build) installed(root *os.Root, image string, key string) (Version, error) {
	if !b.valid() || !digest(image) {
		return Version{}, errors.New("invalid GameCore identity")
	}
	v := Version{Build: Build{ID: b.ID, DLL: b.DLL, Image: image}}
	data, err := readLocal(root, filepath.Join(v.directory(), "release.json"))
	if errors.Is(err, fs.ErrNotExist) && image == b.Image {
		return v, nil
	}
	if err != nil {
		return Version{}, err
	}
	var a archive
	if decode(data, &a) != nil || a.Image != image || !a.approved(b, key) {
		return Version{}, errors.New("invalid GameCore release approval")
	}
	v.Release = a.Release
	return v, nil
}

func (b Build) AuthorizesFile(home, path, image string) bool {
	v := Build{ID: b.ID, DLL: b.DLL, Image: image}
	want, err := v.Library(home)
	if err != nil || filepath.Clean(path) != want {
		return false
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return false
	}
	defer root.Close()
	_, err = b.installed(root, image, releaseKey)
	return err == nil
}

func (b Build) selection() string {
	return filepath.Join(filepath.Dir(b.directory()), "active-"+b.Image+".txt")
}

func (b Build) Selected(home string) (Version, error) {
	if home == "" || !b.valid() {
		return Version{}, nil
	}
	root, err := os.OpenRoot(home)
	if errors.Is(err, fs.ErrNotExist) {
		return Version{}, nil
	}
	if err != nil {
		return Version{}, err
	}
	defer root.Close()
	data, err := readLocal(root, b.selection())
	if errors.Is(err, fs.ErrNotExist) {
		return Version{}, nil
	}
	if err != nil {
		return Version{}, err
	}
	return b.installed(root, strings.TrimSuffix(string(data), "\n"), releaseKey)
}

func (v Version) verifyFile(root *os.Root) error {
	path := filepath.Join(v.directory(), assets.PackagedGameCoreName)
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxPackage {
		return errors.New("invalid installed GameCore file")
	}
	f, err := root.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, maxPackage+1))
	if err != nil {
		return err
	}
	if n != info.Size() || hex.EncodeToString(hash.Sum(nil)) != v.Image {
		return errors.New("installed GameCore checksum mismatch")
	}
	return nil
}

func (b Build) Installed(home string) ([]Version, error) {
	if home == "" || !b.valid() {
		return nil, nil
	}
	root, err := os.OpenRoot(home)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.Dir(b.directory()))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var out []Version
	for _, entry := range entries {
		if !entry.IsDir() || !digest(entry.Name()) {
			continue
		}
		v, err := b.installed(root, entry.Name(), releaseKey)
		if err == nil && v.verifyFile(root) == nil {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b Version) int { return strings.Compare(a.Image, b.Image) })
	return out, nil
}

func (b Build) Select(home, image string) error {
	if _, err := b.Library(home); err != nil {
		return err
	}
	root, err := os.OpenRoot(home)
	if image == "" && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	if image == "" {
		err = root.Remove(b.selection())
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	v, err := b.installed(root, image, releaseKey)
	if err != nil {
		return err
	}
	if err = v.verifyFile(root); err != nil {
		return err
	}
	return writePreference(root, home, b.selection(), image)
}

func writePreference(root *os.Root, home, name, value string) error {
	f, err := os.CreateTemp(home, ".active-")
	if err != nil {
		return err
	}
	tmp := filepath.Base(f.Name())
	defer root.Remove(tmp)
	_, err = io.WriteString(f, value+"\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Rename(tmp, name)
}

func (b Build) variantPath() string {
	return filepath.Join(b.DLL, runtime.GOOS+"-"+runtime.GOARCH, "variant.txt")
}

func (b Build) Variant(home string) (string, error) {
	if home == "" {
		return b.DLL, nil
	}
	if !filepath.IsAbs(home) || !digest(b.DLL) {
		return "", errors.New("invalid storage or source for GameCore variant")
	}
	root, err := os.OpenRoot(home)
	if errors.Is(err, fs.ErrNotExist) {
		return b.DLL, nil
	}
	if err != nil {
		return "", err
	}
	defer root.Close()
	data, err := readLocal(root, b.variantPath())
	if errors.Is(err, fs.ErrNotExist) {
		return b.DLL, nil
	}
	if err != nil {
		return "", err
	}
	chosen := strings.TrimSuffix(string(data), "\n")
	if !digest(chosen) {
		return "", errors.New("invalid GameCore variant preference")
	}
	return chosen, nil
}

func (b Build) SelectVariant(home, rules string) error {
	if !filepath.IsAbs(home) || !digest(b.DLL) {
		return errors.New("invalid storage or source for GameCore variant")
	}
	if !digest(rules) {
		return errors.New("invalid GameCore variant")
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = root.MkdirAll(filepath.Dir(b.variantPath()), 0700); err != nil {
		return err
	}
	return writePreference(root, home, b.variantPath(), rules)
}
