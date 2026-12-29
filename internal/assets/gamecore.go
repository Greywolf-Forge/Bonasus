package assets

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func (c *Catalog) ModGameCore() (Source, string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return Source{}, "", fs.ErrClosed
	}
	if c.modName == "" {
		return Source{}, "", nil
	}

	l := &c.layers[len(c.layers)-1]
	if l.name != c.modName {
		return Source{}, "", errors.New("selected mod has no asset root")
	}
	dll, err := l.rulesFile(true)
	return dll.Source, dll.SHA256, err
}

const (
	packagedELF     = "libCvGameCoreDLL.so"
	packagedPE      = "X5GameCore.dll"
	SourceRulesName = "BonasusGameCore.source"
)

func packagedProvider(name string) bool {
	return strings.EqualFold(name, packagedELF) || strings.EqualFold(name, packagedPE)
}

func libraryOnlyMod(parent *os.Root, name string) (bool, error) {
	assets := filepath.Join(name, "Assets")
	entries, err := fs.ReadDir(parent.FS(), filepath.ToSlash(assets))
	if isMissing(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	found := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !packagedProvider(entry.Name()) {
			return false, nil
		}
		found = true
	}
	if !found {
		return false, nil
	}
	entries, err = fs.ReadDir(parent.FS(), filepath.ToSlash(name))
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !strings.EqualFold(entry.Name(), "Assets") && !strings.HasPrefix(entry.Name(), ".") {
			return false, nil
		}
	}
	return true, nil
}

func installedModFolder(parent *os.Root, name string) (*os.Root, error) {
	mod, err := folder(parent, name)
	if err != nil {
		return nil, err
	}
	only, err := libraryOnlyMod(mod, ".")
	if err != nil || only {
		mod.Close()
		if err == nil {
			err = fmt.Errorf("%s contains only a GameCore library, mod data missing: %w", name, fs.ErrNotExist)
		}
		return nil, err
	}
	return mod, nil
}

func (c *Catalog) GameCoreFiles() (Source, string, string, error) {
	dll, native, err := c.GameCorePair()
	return dll.Source, dll.SHA256, native, err
}

type RulesFile struct {
	Source
	SHA256 string
	Base   bool
	PE32   bool
}

func (c *Catalog) GameCorePair() (RulesFile, string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return RulesFile{}, "", fs.ErrClosed
	}
	if len(c.layers) < 3 {
		return RulesFile{}, "", errors.New("missing BTS asset root")
	}
	base := &c.layers[2]
	if c.modName != "" {
		mod := &c.layers[len(c.layers)-1]
		if mod.name != c.modName {
			return RulesFile{}, "", errors.New("selected mod has no asset root")
		}
		dll, native, err := mod.gameCoreFiles(true)
		if err != nil || dll.SHA256 != "" || native != "" {
			return dll, native, err
		}
	}
	dll, native, err := base.gameCoreFiles(false)
	dll.Base = true
	return dll, native, err
}

func (l *layer) gameCoreFiles(allowSource bool) (RulesFile, string, error) {
	dll, err := l.rulesFile(allowSource)
	if err != nil {
		return RulesFile{}, "", err
	}
	st, err := l.root.Lstat(NativeGameCoreName)
	if isMissing(err) {
		return dll, "", nil
	}
	if err != nil {
		return RulesFile{}, "", err
	}
	native := filepath.Join(l.root.Name(), NativeGameCoreName)
	if !st.Mode().IsRegular() || dll.SHA256 == "" {
		return RulesFile{}, "", fmt.Errorf("%s requires a regular native file alongside CvGameCoreDLL.dll or %s", native, SourceRulesName)
	}
	return dll, native, nil
}

func (l *layer) rulesFile(allowSource bool) (RulesFile, error) {
	actual, err := storedPath(l.root, "CvGameCoreDLL.dll")
	source := allowSource && isMissing(err)
	if source {
		actual, err = storedPath(l.root, SourceRulesName)
	}
	if isMissing(err) {
		return RulesFile{}, nil
	}
	if err != nil {
		return RulesFile{}, err
	}
	f, err := l.root.OpenFile(actual, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return RulesFile{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return RulesFile{}, err
	}
	if !st.Mode().IsRegular() {
		return RulesFile{}, fmt.Errorf("%s/%s is not a regular GameCore file", l.name, actual)
	}
	hash := sha256.New()
	if source {
		io.WriteString(hash, "bonasus.gamecore.source.v1\x00")
	}
	n, err := io.Copy(hash, f)
	if err != nil {
		return RulesFile{}, err
	}
	return RulesFile{Source: Source{Layer: l.name, Path: actual, Size: n},
		SHA256: hex.EncodeToString(hash.Sum(nil)), PE32: !source && windowsDLL(f, n)}, nil
}

func windowsDLL(f *os.File, size int64) bool {
	var dos [64]byte
	if _, err := f.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return false
	}
	le := binary.LittleEndian
	offset := int64(le.Uint32(dos[60:]))
	var header [26]byte
	if _, err := f.ReadAt(header[:], offset); err != nil || string(header[:4]) != "PE\x00\x00" {
		return false
	}
	sections := int64(le.Uint16(header[6:]))
	optional := int64(le.Uint16(header[20:]))
	return le.Uint16(header[4:]) == 0x14c && le.Uint16(header[22:])&0x2000 != 0 &&
		le.Uint16(header[24:]) == 0x10b && optional >= 96 && sections > 0 &&
		offset+24+optional+sections*40 <= size
}
