// SPDX-License-Identifier: MIT

package corepackage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"bonasusx5/internal/assets"
)

const (
	localABI      = "x5_sdk_adapter_v1"
	localTarget   = runtime.GOOS + "-" + runtime.GOARCH
	localManifest = "gamecore.json"
)

var localID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)

type LocalSource struct {
	Directory string
	Rules     string
}

type localDescriptor struct {
	Schema   int      `json:"schema"`
	ID       string   `json:"id"`
	Version  string   `json:"version"`
	Variant  string   `json:"variant"`
	Saves    string   `json:"saves"`
	Rules    string   `json:"rules"`
	ABI      string   `json:"abi"`
	Adapter  string   `json:"adapter"`
	Contract string   `json:"contract"`
	Requires []string `json:"requires"`
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	Image    string   `json:"library_sha256"`
	Size     int64    `json:"bytes"`
}

type LocalPackage struct {
	localDescriptor
	source       LocalSource
	folder       string
	adapterImage string
}

func (s LocalSource) valid() bool {
	return filepath.IsAbs(s.Directory) && digest(s.Rules)
}

func (s LocalSource) store() string {
	dir := filepath.Clean(s.Directory)
	if runtime.GOOS == "windows" {
		dir = strings.ToLower(dir)
	}
	return filepath.Join("local", localTarget, checksum([]byte(dir+"\x00"+s.Rules)))
}

func (p LocalPackage) Path() string {
	return filepath.Join(p.folder, assets.PackagedGameCoreName)
}

func (p LocalPackage) SaveKey() string {
	return checksum([]byte(strings.Join([]string{"bonasus.local.save.v1", p.Rules, p.ID, p.Variant, p.Adapter, p.Saves}, "\x00")))
}

func (p LocalPackage) Key() string {
	data, _ := json.Marshal(p.localDescriptor)
	return checksum(data)
}

func (p LocalPackage) Approved(adapterImage string) bool {
	return digest(adapterImage) && adapterImage == p.adapterImage
}

func localInfo(data []byte, rules string) (localDescriptor, error) {
	var d localDescriptor
	if err := uniqueLocalFields(data); err != nil {
		return d, err
	}
	if err := decode(data, &d); err != nil {
		return d, err
	}
	if d.Schema != 1 || d.ABI != localABI {
		return d, fmt.Errorf("unsupported local GameCore schema %d or ABI %q", d.Schema, d.ABI)
	}
	if d.OS != runtime.GOOS || d.Arch != runtime.GOARCH {
		return d, fmt.Errorf("local GameCore requires %s-%s, player is %s", d.OS, d.Arch, localTarget)
	}
	if !slices.Equal(d.Requires, []string{"classic-campaign-v1"}) {
		return d, fmt.Errorf("unsupported local GameCore services %q", d.Requires)
	}
	if !digest(d.Rules) || d.Rules != rules {
		return d, errors.New("local GameCore does not match the installed mod DLL or source receipt")
	}
	if !localID.MatchString(d.ID) || !localID.MatchString(d.Version) || !localID.MatchString(d.Variant) ||
		!localID.MatchString(d.Saves) || !profileID.MatchString(d.Adapter) || !digest(d.Contract) ||
		!digest(d.Image) || d.Size <= 0 || d.Size > maxPackage {
		return d, errors.New("invalid local GameCore metadata")
	}
	return d, nil
}

func uniqueLocalFields(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if first, err := d.Token(); err != nil || first != json.Delim('{') {
		return errors.New("expected a local GameCore manifest object")
	}
	seen := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || key != strings.ToLower(key) || seen[key] {
			return fmt.Errorf("invalid or duplicate GameCore field %q", key)
		}
		seen[key] = true
		var skip json.RawMessage
		if err := d.Decode(&skip); err != nil {
			return err
		}
	}
	return nil
}

func checkStamp(f io.ReaderAt, size int64, system, contract string) error {
	le := binary.LittleEndian
	read := func(off uint64, b []byte) bool {
		if off > uint64(size) || uint64(len(b)) > uint64(size)-off {
			return false
		}
		_, err := f.ReadAt(b, int64(off))
		return err == nil
	}
	var h [64]byte
	var offset, length uint64
	switch system {
	case "linux":
		if !read(0, h[:]) || string(h[:7]) != "\x7fELF\x02\x01\x01" ||
			le.Uint16(h[16:]) != 3 || le.Uint16(h[18:]) != 62 || le.Uint16(h[58:]) != 64 {
			return errors.New("expected a Linux x64 shared library")
		}
		table := le.Uint64(h[40:])
		count, stringsIndex := uint64(le.Uint16(h[60:])), uint64(le.Uint16(h[62:]))
		if table > uint64(size) || count > 1024 || stringsIndex >= count || !read(table+64*stringsIndex, h[:]) ||
			le.Uint32(h[4:]) != 3 {
			return errors.New("invalid ELF section names")
		}
		names, limit := le.Uint64(h[24:]), le.Uint64(h[32:])
		if names > uint64(size) || limit > uint64(size)-names {
			return errors.New("invalid ELF section names")
		}
		for i := uint64(0); i < count; i++ {
			if !read(table+64*i, h[:]) {
				return errors.New("truncated ELF section table")
			}
			n := uint64(le.Uint32(h[:]))
			var name [7]byte
			if n+7 <= limit && read(names+n, name[:]) && string(name[:]) == ".x5sdk\x00" {
				if offset != 0 || le.Uint32(h[4:]) != 1 || le.Uint64(h[8:])&0x800 != 0 {
					return errors.New("invalid ELF GameCore contract section")
				}
				offset, length = le.Uint64(h[24:]), le.Uint64(h[32:])
			}
		}
	case "windows":
		if !read(0, h[:]) || string(h[:2]) != "MZ" ||
			!read(uint64(le.Uint32(h[60:])), h[:26]) || string(h[:4]) != "PE\x00\x00" ||
			le.Uint16(h[4:]) != 0x8664 || le.Uint16(h[22:])&0x2000 == 0 || le.Uint16(h[24:]) != 0x20b {
			return errors.New("expected a Windows x64 DLL")
		}
		count := uint64(le.Uint16(h[6:]))
		table := uint64(le.Uint32(h[60:])) + 24 + uint64(le.Uint16(h[20:]))
		for i := uint64(0); i < count; i++ {
			if count > 96 || !read(table+40*i, h[:40]) {
				return errors.New("invalid PE section table")
			}
			if string(h[:8]) == ".x5sdk\x00\x00" {
				if offset != 0 {
					return errors.New("duplicate PE GameCore contract section")
				}
				offset, length = uint64(le.Uint32(h[20:])), uint64(le.Uint32(h[16:]))
			}
		}
	}
	var stamp [4096]byte
	if offset == 0 || length == 0 || length > uint64(len(stamp)) || !read(offset, stamp[:length]) {
		return errors.New("missing embedded GameCore SDK contract")
	}
	if !bytes.Equal(bytes.TrimRight(stamp[:length], "\x00"), []byte(localABI+"/"+contract)) {
		return errors.New("embedded GameCore SDK contract differs from manifest")
	}
	return nil
}

func (p LocalPackage) verify(root *os.Root, output io.Writer) error {
	info, err := root.Lstat(assets.PackagedGameCoreName)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != p.Size {
		return errors.New("invalid local GameCore file or size")
	}
	f, err := root.Open(assets.PackagedGameCoreName)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(output, hash), io.LimitReader(f, p.Size+1))
	if err != nil {
		return err
	}
	if n != p.Size || hex.EncodeToString(hash.Sum(nil)) != p.Image {
		return errors.New("local GameCore SHA-256 mismatch")
	}
	return checkStamp(f, p.Size, runtime.GOOS, p.Contract)
}

func (s LocalSource) read(root *os.Root, name string, stored bool) (LocalPackage, error) {
	var p LocalPackage
	dir := name
	if !stored {
		dir = filepath.Join(name, localTarget)
	}
	info, err := root.Lstat(dir)
	if err != nil {
		return p, err
	}
	if !info.IsDir() {
		return p, fmt.Errorf("expected a local GameCore directory %q", dir)
	}
	r, err := root.OpenRoot(dir)
	if err != nil {
		return p, err
	}
	defer r.Close()
	data, err := readLocal(r, localManifest)
	if err != nil {
		return p, err
	}
	p.localDescriptor, err = localInfo(data, s.Rules)
	if err != nil {
		return p, err
	}
	p.source, p.folder = s, r.Name()
	if stored {
		adapter, err := readLocal(r, "adapter.txt")
		if err != nil {
			return p, err
		}
		p.adapterImage = strings.TrimSuffix(string(adapter), "\n")
		if !digest(p.adapterImage) || name != p.receipt() {
			return p, errors.New("local GameCore approval does not match this build")
		}
	}
	return p, p.verify(r, io.Discard)
}

func (p LocalPackage) receipt() string {
	return checksum([]byte(p.Key() + p.adapterImage))
}

func (s LocalSource) Packages(home string) ([]LocalPackage, error) {
	if !s.valid() {
		return nil, errors.New("missing mod folder or rules for local GameCore")
	}
	var result []LocalPackage
	var warning error
	seen := make(map[string]bool)
	scan := func(path string, stored bool) error {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a directory at %s", path)
		}
		root, err := os.OpenRoot(path)
		if err != nil {
			return err
		}
		defer root.Close()
		items, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return err
		}
		for _, item := range items {
			if !item.IsDir() || stored && !digest(item.Name()) {
				continue
			}
			p, err := s.read(root, item.Name(), stored)
			if err != nil {
				warning = errors.Join(warning, fmt.Errorf("%s (%s): %w", item.Name(), localTarget, err))
			} else if stored || !seen[p.Key()] {
				result = append(result, p)
				seen[p.Key()] = true
			}
		}
		return nil
	}
	if filepath.IsAbs(home) {
		err := scan(filepath.Join(home, s.store()), true)
		warning = errors.Join(warning, err)
	}
	err := scan(filepath.Join(s.Directory, "Bonasus"), false)
	return result, errors.Join(warning, err)
}

func (s LocalSource) Active(home string) (LocalPackage, error) {
	var p LocalPackage
	if home == "" || !s.valid() {
		return p, nil
	}
	if !filepath.IsAbs(home) {
		return p, errors.New("expected an absolute GameCore storage directory")
	}
	root, err := os.OpenRoot(filepath.Join(home, s.store()))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	defer root.Close()
	data, err := readLocal(root, "active.txt")
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	key := strings.TrimSuffix(string(data), "\n")
	if !digest(key) {
		return p, errors.New("invalid local GameCore selection")
	}
	return s.read(root, key, true)
}

func (p LocalPackage) CheckActive(home string) error {
	active, err := p.source.Active(home)
	if err != nil {
		return err
	}
	if p.Image == "" || active.receipt() != p.receipt() || active.Path() != p.Path() {
		return errors.New("local GameCore selection changed")
	}
	return nil
}

func (p LocalPackage) Activate(ctx context.Context, home, adapterImage string) error {
	if !filepath.IsAbs(home) || !p.source.valid() || !digest(adapterImage) {
		return errors.New("missing local GameCore storage or adapter")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(p.localDescriptor)
	if err != nil {
		return err
	}
	if _, err = localInfo(data, p.source.Rules); err != nil {
		return err
	}
	p.adapterImage = adapterImage
	path := filepath.Join(home, p.source.store())
	if err = os.MkdirAll(path, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	key := p.receipt()
	if _, err = root.Lstat(key); errors.Is(err, fs.ErrNotExist) {
		tmp, err := os.MkdirTemp(path, ".install-")
		if err != nil {
			return err
		}
		stage := filepath.Base(tmp)
		defer root.RemoveAll(stage)
		in, err := os.OpenRoot(p.folder)
		if err != nil {
			return err
		}
		defer in.Close()
		file, err := root.OpenFile(filepath.Join(stage, assets.PackagedGameCoreName), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		if err = errors.Join(p.verify(in, file), file.Close()); err != nil {
			return err
		}
		if err = root.WriteFile(filepath.Join(stage, localManifest), data, 0600); err != nil {
			return err
		}
		if err = root.WriteFile(filepath.Join(stage, "adapter.txt"), []byte(adapterImage+"\n"), 0600); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = root.Rename(stage, key); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if _, err = p.source.read(root, key, true); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return writePreference(root, path, "active.txt", key)
}

func (s LocalSource) Clear(home string) error {
	if !filepath.IsAbs(home) || !s.valid() {
		return nil
	}
	err := os.Remove(filepath.Join(home, s.store(), "active.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
