// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"io"
	"sync"
)

type currentSourceNIFReader struct {
	mu      sync.Mutex
	stream  currentSourceStream
	pending *CurrentSourceCleanupError
	retired bool
}

func isCurrentNIFImageRecord(kind string) bool {
	return kind == "NiPixelData" || kind == "NiPalette"
}

func (r *currentSourceNIFReader) hold(cause error) (*CurrentPixelData, error) {
	r.pending = &CurrentSourceCleanupError{cause: cause, stream: &r.stream}
	return nil, r.pending
}

func (r *currentSourceNIFReader) read(a *CurrentAssets, file io.Reader, size int64) (*CurrentPixelData, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.retired {
		return nil, errors.New("SOURCE NIF reader has been destroyed")
	}
	if a == nil || a.issuer == nil || a.issuer != r.stream.issuer {
		return nil, errors.New("SOURCE NIF reader and catalog belong to different processes")
	}
	if r.pending != nil {
		if !r.pending.finished {
			return nil, r.pending
		}
		r.pending = nil
	}

	if err := r.stream.clearSourceFooter(); err != nil {
		return r.hold(err)
	}
	data, err := readSourceFile(file, size)
	if err != nil {
		return r.hold(err)
	}
	if int64(len(data)) != size {
		return r.hold(fmt.Errorf("SOURCE NIF FILE size %d differs from reached size %d", len(data), size))
	}
	header, err := decodeCurrentSourceHeader(data)
	if err != nil {
		return r.hold(err)
	}
	if !header.HasInlineRecordTypes && len(header.RecordTypeIndices) != int(header.RecordCount) {
		return r.hold(errors.New("SOURCE NIF image factory table has inconsistent record count"))
	}
	if err := r.stream.beginLoad(a, header); err != nil {
		return r.hold(err)
	}
	if _, _, err := r.stream.constructRecords(header); err != nil {
		return r.hold(err)
	}

	if _, err := walkNIFRecordsSource(data, header, &r.stream); err != nil {
		return r.hold(err)
	}
	if err := r.stream.linkRecords(nil); err != nil {
		return r.hold(err)
	}

	if err := r.stream.cleanup(); err != nil {
		return r.hold(err)
	}

	if len(r.stream.avRoots) != 1 {
		return nil, nil
	}
	return r.stream.avRoots[0].value.pixels, nil
}

func (a *CurrentAssets) readSourceTextureNIF(file io.ReadCloser, size int64) (*CurrentPixelData, error) {
	pixels, readErr := a.issuer.sourceNIF.read(a, file, size)
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	if pixels == nil {
		return nil, nil
	}
	if err := pixels.Retain(); err != nil {
		return nil, err
	}
	return pixels, nil
}

func (p *EffectIssuer) CloseSourceNIFReader() error {
	if p == nil {
		return errors.New("SOURCE NIF reader has no process issuer")
	}
	r := &p.sourceNIF
	r.mu.Lock()
	defer r.mu.Unlock()
	r.retired = true
	if r.pending != nil {
		if err := r.pending.FinishCleanup(); err != nil {
			return err
		}
		r.pending = nil
	}
	if err := r.stream.cleanup(); err != nil {
		return err
	}
	return r.stream.destroySourceStream()
}
