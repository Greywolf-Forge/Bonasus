package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

type EffectFile struct {
	Name   string
	SHA256 string
	Source Source
	data   []byte
}

func (f EffectFile) Bytes() []byte { return bytes.Clone(f.data) }

type EffectLibrary struct {
	sha256 string
	files  []EffectFile

	registrationKind  effectRegistrationKind
	registrationOrder []int
}

type effectRegistrationKind uint8

const (
	effectRegistrationUnknown effectRegistrationKind = iota
	effectRegistrationWineCachyOS11ASCIIFlat
)

type EffectRegistrationProfile struct {
	library *EffectLibrary
	kind    effectRegistrationKind
}

func (p EffectRegistrationProfile) QualifiedFor(library *EffectLibrary) bool {
	return library != nil && p.library == library &&
		p.kind == effectRegistrationWineCachyOS11ASCIIFlat && library.registrationKind == p.kind
}

func (p EffectRegistrationProfile) Name() string {
	if p.QualifiedFor(p.library) {
		return "wine-cachyos11-i386-ascii-flat"
	}
	return "unknown"
}

func (l *EffectLibrary) SHA256() string      { return l.sha256 }
func (l *EffectLibrary) Files() []EffectFile { return slices.Clone(l.files) }

func (l *EffectLibrary) RegistrationFiles() ([]EffectFile, EffectRegistrationProfile) {
	if l == nil {
		return nil, EffectRegistrationProfile{}
	}
	if l.registrationKind == effectRegistrationUnknown {
		return l.Files(), EffectRegistrationProfile{}
	}
	files := make([]EffectFile, len(l.registrationOrder))
	for i, index := range l.registrationOrder {
		files[i] = l.files[index]
	}
	return files, EffectRegistrationProfile{library: l, kind: l.registrationKind}
}

func effectRegistrationProfileFor(entries []fs.DirEntry) effectRegistrationKind {
	for _, entry := range entries {
		for i := 0; i < len(entry.Name()); i++ {
			if entry.Name()[i] >= 0x80 {
				return effectRegistrationUnknown
			}
		}
		info, err := entry.Info()
		if err != nil || info == nil || !info.Mode().IsRegular() || !entry.Type().IsRegular() {
			return effectRegistrationUnknown
		}
	}
	return effectRegistrationWineCachyOS11ASCIIFlat
}

func effectRegistrationASCIIUpper(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

func compareEffectRegistrationNames(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		left, right := effectRegistrationASCIIUpper(a[i]), effectRegistrationASCIIUpper(b[i])
		if left < right {
			return -1
		}
		if left > right {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}

	return strings.Compare(a, b)
}

func (c *Catalog) EffectLibrarySHA() (string, error) {
	library, err := c.EffectLibrary()
	if err != nil {
		return "", err
	}
	return library.SHA256(), nil
}

func (c *Catalog) EffectLibrary() (*EffectLibrary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, fs.ErrClosed
	}
	if c.effects == nil {
		return nil, &fs.PathError{Op: "resolve effect library", Path: "Beyond the Sword/Shaders/FXO", Err: fs.ErrNotExist}
	}
	if c.effectLibrary != nil {
		return c.effectLibrary, nil
	}
	entries, err := fs.ReadDir(c.effects.FS(), ".")
	if err != nil {
		return nil, err
	}
	registrationKind := effectRegistrationProfileFor(entries)
	names := map[string]string{}
	var keys []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.EqualFold(path.Ext(entry.Name()), ".fx") {
			continue
		}
		key := asciiFold(entry.Name())
		if other, exists := names[key]; exists {
			return nil, fmt.Errorf("%w: effects %s / %s", ErrAmbiguous, other, entry.Name())
		}
		names[key] = entry.Name()
		keys = append(keys, key)
	}
	slices.Sort(keys)
	library := &EffectLibrary{registrationKind: registrationKind}
	closure := sha256.New()
	for _, key := range keys {
		name := names[key]
		file, source, err := openModule(c.effects, name, Source{Layer: "BTS", Path: "Shaders/FXO/" + name})
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(file)
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		sum := sha256.Sum256(data)
		digest := hex.EncodeToString(sum[:])
		library.files = append(library.files, EffectFile{Name: name, SHA256: digest, Source: source, data: data})
		for _, word := range []string{key, digest} {
			var size [4]byte
			binary.LittleEndian.PutUint32(size[:], uint32(len(word)))
			closure.Write(size[:])
			io.WriteString(closure, word)
		}
	}
	library.sha256 = hex.EncodeToString(closure.Sum(nil))
	if registrationKind == effectRegistrationWineCachyOS11ASCIIFlat {
		library.registrationOrder = make([]int, len(library.files))
		for i := range library.registrationOrder {
			library.registrationOrder[i] = i
		}
		slices.SortFunc(library.registrationOrder, func(a, b int) int {
			return compareEffectRegistrationNames(library.files[a].Name, library.files[b].Name)
		})
	}
	c.effectLibrary = library
	return library, nil
}
