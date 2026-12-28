// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync"

	"bonasusx5/internal/assets"
)

type currentSourceFilePolicy struct {
	mu              sync.Mutex
	reference       string
	sharedDirectory string
	customFactory   bool
	customExists    bool
	filesystem      *CurrentSourceFileSystem
}

func (p *EffectIssuer) InitializeGameSourceFiles() error {
	if p == nil {
		return errors.New("CURRENT source file startup has no process issuer")
	}
	p.sourceFiles.mu.Lock()
	defer p.sourceFiles.mu.Unlock()
	if !p.sourceFiles.customFactory {
		p.sourceFiles.sharedDirectory = "Art\\Shared\\"
		p.sourceFiles.customFactory = true
		p.sourceFiles.customExists = true
	}
	return nil
}

func (p *EffectIssuer) replaceSourceFileReference(reference string) (string, error) {
	if p == nil {
		return "", errors.New("CURRENT source file reference has no process issuer")
	}
	p.sourceFiles.mu.Lock()
	defer p.sourceFiles.mu.Unlock()
	previous := p.sourceFiles.reference
	p.sourceFiles.reference = sourceCString(reference)
	return previous, nil
}

func (p *EffectIssuer) openCurrentSourceFile(c *assets.Catalog, filename string) (io.ReadCloser, assets.Source, error) {
	return p.openSourceFileAt(c, filename, nil)
}

func (p *EffectIssuer) sourceFileReference(saved *string) string {
	if saved != nil {
		return *saved
	}
	p.sourceFiles.mu.Lock()
	defer p.sourceFiles.mu.Unlock()
	return p.sourceFiles.reference
}

func (p *EffectIssuer) openSourceFileAt(c *assets.Catalog, filename string, saved *string) (io.ReadCloser, assets.Source, error) {
	if c == nil {
		return nil, assets.Source{}, errors.New("CURRENT source file has no catalog")
	}
	if p == nil {
		return nil, assets.Source{}, errors.New("CURRENT source file has no process issuer")
	}
	p.sourceFiles.mu.Lock()
	custom := p.sourceFiles.customFactory
	p.sourceFiles.mu.Unlock()
	if !custom {
		return c.Open(filename)
	}
	attempt := 0
	return p.openCurrentGameSourceFileWith(filename, saved, func(candidate string) (io.ReadCloser, assets.Source, error) {
		initial := attempt == 0
		attempt++
		return p.openCurrentIndexedSourceFile(c, candidate, initial)
	})
}

type currentSourceFileOpener func(string) (io.ReadCloser, assets.Source, error)

func (p *EffectIssuer) openCurrentSourceFileWith(filename string, open currentSourceFileOpener) (io.ReadCloser, assets.Source, error) {
	if p == nil || open == nil {
		return nil, assets.Source{}, errors.New("CURRENT source file has no issuer or opener")
	}
	p.sourceFiles.mu.Lock()
	custom := p.sourceFiles.customFactory
	p.sourceFiles.mu.Unlock()
	if !custom {
		return open(filename)
	}
	return p.openCurrentGameSourceFileWith(filename, nil, open)
}

func (p *EffectIssuer) openCurrentGameSourceFileWith(filename string, saved *string, open currentSourceFileOpener) (io.ReadCloser, assets.Source, error) {
	filename = sourceCString(filename)
	if err := admitCurrentSourceFileName(filename); err != nil {
		return nil, assets.Source{}, err
	}
	reader, source, err := open(filename)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return reader, source, err
	}

	search := newCurrentSourceSearchPath()
	hold := func(cause error) (io.ReadCloser, assets.Source, error) {
		return reader, source, &currentSourceFileSearchFrame{
			cause: cause, search: search, reader: reader, source: source,
		}
	}
	if e := search.setRequest(filename); e != nil {
		return hold(e)
	}
	if e := search.setReference(p.sourceFileReference(saved)); e != nil {
		return hold(e)
	}
	if e := search.reset(); e != nil {
		return hold(e)
	}
	var candidate string
	for {
		ok, e := search.next(p, &candidate, 260)
		if e != nil {
			return hold(e)
		}
		if !ok {
			if e := search.destroy(); e != nil {
				return hold(e)
			}
			return nil, assets.Source{}, err
		}
		if e := admitCurrentSourceFileName(candidate); e != nil {
			return hold(e)
		}
		reader, source, err = open(candidate)
		if err == nil {
			if e := search.destroy(); e != nil {
				return hold(e)
			}
			return reader, source, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return hold(err)
		}
	}
}

type currentSourceFileSearchFrame struct {
	cause  error
	search *currentSourceSearchPath
	reader io.ReadCloser
	source assets.Source
}

func (e *currentSourceFileSearchFrame) Error() string {
	return "SOURCE FILE local search frame is pending: " + e.cause.Error()
}
func (e *currentSourceFileSearchFrame) Unwrap() error { return e.cause }

func (e *currentSourceFileSearchFrame) FinishCleanup() error {
	if e == nil {
		return nil
	}
	return e
}

type currentSourceFileName struct {
	drive, directory, base, extension string
}

func splitCurrentSourceFileName(name string) (currentSourceFileName, error) {
	var result currentSourceFileName
	name = sourceCString(name)
	if len(name) >= 2 && name[1] == ':' {
		result.drive, name = name[:2], name[2:]
	}
	if at := strings.LastIndexAny(name, "/\\"); at >= 0 {
		result.directory, name = name[:at+1], name[at+1:]
	}
	if at := strings.LastIndexByte(name, '.'); at >= 0 {
		result.base, result.extension = name[:at], name[at:]
	} else {
		result.base = name
	}
	if len(result.directory) > 255 || len(result.base) > 255 || len(result.extension) > 255 {
		return currentSourceFileName{}, unsupportedCurrent("CURRENT source file exceeds a physical NiFilename256-byte field")
	}
	return result, nil
}

func makeCurrentSourceFileName(name currentSourceFileName, suffix string) (string, error) {
	directory := name.directory
	if suffix != "" {
		if directory != "" && !strings.HasSuffix(directory, "\\") && !strings.HasSuffix(directory, "/") {
			directory += "\\"
		}
		if len(directory) > 255 {
			return "", unsupportedCurrent("CURRENT source file overflows the physical NiFilename directory scratch")
		}
		directory += suffix[:min(len(suffix), 255-len(directory))]
	}
	if directory != "" && !strings.HasSuffix(directory, "\\") && !strings.HasSuffix(directory, "/") {
		directory += "\\"
	}
	result := name.drive + directory + name.base + name.extension
	if len(result) > 259 {
		return "", unsupportedCurrent("CURRENT source file overflows the physical260-byte path output")
	}
	return result, nil
}

func admitCurrentSourceFileName(name string) error {
	check := strings.ReplaceAll(name, "\\", "/")
	if check == "" || strings.HasPrefix(check, "/") || strings.ContainsAny(check, ":\x00") {
		return unsupportedCurrent("CURRENT source file requires an unqualified drive or out-of-catalog path %q", name)
	}
	check = path.Clean(check)
	if check == "." || check == ".." || strings.HasPrefix(check, "../") {
		return unsupportedCurrent("CURRENT source file escapes or names the catalog root: %q", name)
	}
	return nil
}
