// SPDX-License-Identifier: MIT
package assets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

func (c *Catalog) LookupSourceEntry(candidate string) (Source, bool, error) {
	if c == nil {
		return Source{}, false, errors.New("native catalog lookup has no catalog")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	l, owner, found, err := c.lookupSourceEntry(candidate)
	if err != nil || !found {
		return Source{}, found, err
	}
	return l.sourceEntry(owner), true, nil
}

func (c *Catalog) lookupSourceEntry(candidate string) (*layer, catalogOwner, bool, error) {
	if c.closed {
		return nil, catalogOwner{}, false, fs.ErrClosed
	}
	if len(c.layers) == 0 {
		return nil, catalogOwner{}, false, errors.New("native catalog has no completed mounted index")
	}
	if at := strings.IndexByte(candidate, 0); at >= 0 {
		candidate = candidate[:at]
	}

	if candidate == "" {
		return nil, catalogOwner{}, false, nil
	}
	key := CatalogCRC(strings.TrimPrefix(enumName(candidate), ".\\"))
	for i := len(c.layers) - 1; i >= 0; i-- {
		l := &c.layers[i]
		if !l.indexReady {
			return nil, catalogOwner{}, false, errors.New("native catalog index is incomplete")
		}
		if owner, found := l.winners[key]; found {
			return l, owner, true, nil
		}
	}
	return nil, catalogOwner{}, false, nil
}

func (l *layer) sourceEntry(owner catalogOwner) Source {
	if owner.archive < 0 {
		return owner.loose
	}
	return l.archives[owner.archive].entries[owner.entry].payload.Source
}

func (c *Catalog) OpenSourceEntry(candidate string) (reader io.ReadCloser, source Source, found bool, err error) {
	if c == nil {
		return nil, Source{}, false, errors.New("native catalog open has no catalog")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	l, owner, found, err := c.lookupSourceEntry(candidate)
	if err != nil || !found {
		return nil, Source{}, found, err
	}
	reader, source, err = l.openOwner(owner)
	return reader, source, true, err
}

func (l *layer) openOwner(owner catalogOwner) (io.ReadCloser, Source, error) {
	source := l.sourceEntry(owner)
	if owner.archive >= 0 {
		reader, _, err := l.openPacked(l.archives[owner.archive].entries[owner.entry].payload)
		return reader, source, err
	}
	f, err := l.root.OpenFile(source.Path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, source, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, source, errors.Join(err, f.Close())
	}
	if !info.Mode().IsRegular() {
		return nil, source, errors.Join(fmt.Errorf("indexed loose file changed type: %s", source.Path), f.Close())
	}
	source.Size = info.Size()
	return f, source, nil
}

func (l *layer) openPacked(p packed) (io.ReadCloser, Source, error) {
	f, err := l.root.Open(p.Archive)
	if err != nil {
		return nil, Source{}, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, Source{}, errors.Join(err, f.Close())
	}
	if !os.SameFile(info, p.file) || info.Size() != p.file.Size() || !info.ModTime().Equal(p.file.ModTime()) {
		return nil, Source{}, errors.Join(fmt.Errorf("archive changed since mount: %s", p.Archive), f.Close())
	}
	return &packedReader{io.NewSectionReader(f, p.Offset, p.Size), f}, p.Source, nil
}
