// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
	"io/fs"

	"bonasusx5/internal/assets"
)

type CurrentSourceFileSystem struct {
	probe          func(string) (bool, error)
	open           func(string) (io.ReadCloser, assets.Source, bool, error)
	dialogEnabled  bool
	loggingEnabled bool
	errorObserver  func(string, error) error
}

func NewCurrentSourceFileSystem(probe func(string) (bool, error), open func(string) (io.ReadCloser, assets.Source, bool, error)) *CurrentSourceFileSystem {
	return &CurrentSourceFileSystem{probe: probe, open: open, dialogEnabled: false, loggingEnabled: false, errorObserver: nil}
}

func (p *EffectIssuer) BindSourceFileSystem(receiver *CurrentSourceFileSystem) error {
	if p == nil || receiver == nil || receiver.probe == nil {
		return errors.New("CURRENT source presence requires a process and physical probe receiver")
	}
	p.sourceFiles.mu.Lock()
	defer p.sourceFiles.mu.Unlock()
	if p.sourceFiles.filesystem == receiver {
		return nil
	}
	if p.sourceFiles.filesystem != nil {
		return errors.New("CURRENT source presence already belongs to a different process receiver")
	}
	p.sourceFiles.filesystem = receiver
	return nil
}

func (p *EffectIssuer) sourceFileExists(catalog *assets.Catalog, candidate string) (bool, error) {
	if p == nil {
		return false, errors.New("CURRENT source Exists has no process")
	}
	p.sourceFiles.mu.Lock()
	custom := p.sourceFiles.customExists
	p.sourceFiles.mu.Unlock()
	if !custom {
		return false, unsupportedCurrent("no default file provider for existence check")
	}
	_, found, err := catalog.LookupSourceEntry(candidate)
	if err != nil || found {
		return found, err
	}
	p.sourceFiles.mu.Lock()
	receiver := p.sourceFiles.filesystem
	p.sourceFiles.mu.Unlock()
	if receiver == nil || receiver.probe == nil {
		return false, unsupportedCurrent("SOURCE Exists reached ambient OS presence without its process receiver for %q", candidate)
	}
	return receiver.probe(sourceCString(candidate))
}

func (p *EffectIssuer) openCurrentIndexedSourceFile(catalog *assets.Catalog, candidate string, initial bool) (io.ReadCloser, assets.Source, error) {
	reader, source, found, err := catalog.OpenSourceEntry(candidate)
	if err != nil {
		if found {
			return reader, source, unsupportedCurrent("SOURCE indexed FILE %q in %s/%s is unavailable: %v", candidate, source.Layer, source.Path, err)
		}
		return reader, source, err
	}
	if found {
		return reader, source, nil
	}
	p.sourceFiles.mu.Lock()
	receiver := p.sourceFiles.filesystem
	p.sourceFiles.mu.Unlock()
	if receiver == nil || receiver.open == nil {
		return nil, assets.Source{}, unsupportedCurrent("SOURCE FILE reached ambient Open without its process receiver for %q", candidate)
	}
	reader, source, found, err = receiver.open(sourceCString(candidate))
	if err != nil {
		return reader, source, unsupportedCurrent("SOURCE ambient FILE %q has an unqualified I/O result: %v", candidate, err)
	}
	if found {
		if reader == nil {
			return nil, source, errors.New("SOURCE ambient FILE returned presence without its physical reader")
		}
		return reader, source, nil
	}
	if reader != nil {
		return reader, source, errors.New("SOURCE ambient FILE returned a reader for a missing file")
	}

	if initial && (receiver.dialogEnabled || receiver.loggingEnabled) {
		return nil, source, unsupportedCurrent("SOURCE FILE failure reached an unqualified UI or diagnostic sink")
	}

	if receiver.errorObserver != nil {
		return nil, source, unsupportedCurrent("SOURCE FILE failure reached an unqualified error observer")
	}
	return nil, source, &fs.PathError{Op: "source-file", Path: candidate, Err: fs.ErrNotExist}
}
