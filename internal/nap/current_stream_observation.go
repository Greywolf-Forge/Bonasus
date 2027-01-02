// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
	"io/fs"

	"bonasusx5/internal/assets"
)

type CurrentFileObservation struct {
	Attempts []string
	Opened   *AssetRef `json:",omitempty"`
}

func (p *EffectIssuer) ObserveCurrentStreamFile(c *assets.Catalog, requested string) (out CurrentFileObservation, err error) {
	if p == nil || c == nil {
		return out, errors.New("file observation requires a live process and catalog")
	}
	p.sourceFiles.mu.Lock()
	custom := p.sourceFiles.customFactory
	p.sourceFiles.mu.Unlock()
	if !custom {
		return out, errors.New("file observation requires game file startup")
	}
	stream, err := newCurrentSourceStreamOwner(p)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, stream.destroySourceStream()) }()
	reference := sourceCString(requested)
	if err := stream.setFilename(reference); err != nil {
		return out, err
	}
	reader, source, err := p.openCurrentGameSourceFileWith(stream.filename, &reference, func(name string) (io.ReadCloser, assets.Source, error) {
		out.Attempts = append(out.Attempts, name)
		return p.openCurrentIndexedSourceFile(c, name, len(out.Attempts) == 1)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	_, opened, err := sourceBytesFromReader(reader, source)
	if err != nil {
		return out, err
	}
	out.Opened = &opened
	return out, nil
}
