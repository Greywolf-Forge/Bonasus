// SPDX-License-Identifier: MIT
package nap

import (
	"bufio"
	"bytes"
	"errors"
)

type currentKFMemoryRoundtrip struct {
	stream                   *currentSourceStream
	writer                   *currentSourceMemoryWriter
	buffer                   *currentSourceMemoryBuffer
	length                   uint32
	innerOutput, outerOutput *CurrentControllerSequenceSlot
	source                   *CurrentKFSource
}

func (s *currentSourceStream) loadKFMemory(assets *CurrentAssets, data []byte) (NIFContainerHeader, NIFRecordWalk, error) {
	header, err := readNIFContainerHeaderAtBase(bufio.NewReader(bytes.NewReader(data)), int64(len(data)), true,
		func(base NIFContainerHeader) error {
			if base.VersionCode != currentKFSourceVersion || base.HasInlineRecordTypes {
				return unsupportedCurrent("SOURCE KF memory Load needs the qualified20.0.0.4 writer ABI")
			}
			return s.beginLoadOperation(assets, base, true)
		})
	if err != nil {
		return header, NIFRecordWalk{}, err
	}
	if len(header.RecordTypeIndices) != int(header.RecordCount) {
		return header, NIFRecordWalk{}, errors.New("SOURCE KF memory factory table has inconsistent count")
	}
	if _, _, err = s.constructRecords(header); err != nil {
		return header, NIFRecordWalk{}, err
	}
	walk, err := walkNIFRecordsSource(data, header, s)
	if err != nil {
		return header, walk, err
	}
	if err = s.linkKFRecords(data, s.filename, header, walk, AssetRef{}); err != nil {
		return header, walk, err
	}
	if err = s.cleanup(); err != nil {
		return header, walk, err
	}
	return header, walk, nil
}

func (a *CurrentAssets) roundtripKFMemory(f *currentKFAcquisition) (*CurrentKFSource, error) {
	m := &currentKFMemoryRoundtrip{innerOutput: new(CurrentControllerSequenceSlot), outerOutput: new(CurrentControllerSequenceSlot)}
	f.memory = m
	f.phase = "scene copy: save input reference"
	var err error
	f.previousReference, err = a.issuer.replaceSourceFileReference(f.key)
	if err != nil {
		return nil, err
	}
	f.referenceSet = true
	f.phase = "scene copy: create stream"
	m.stream, err = newCurrentSourceStreamOwner(a.issuer)
	f.stream = m.stream
	if err != nil {
		return nil, err
	}
	s := m.stream
	s.kfSource = true
	f.phase = "scene copy: insert root"
	s.avRoots = append(s.avRoots, currentSourceRootSlot{})
	if err = s.avRoots[0].Set(currentSourceRootReference{sequence: f.local.Borrow().sequence}); err != nil {
		return nil, err
	}
	f.phase = "scene copy: register and serialize"
	m.writer = newCurrentSourceMemoryWriter()
	if err = s.saveRegistered(m.writer); err != nil {
		return nil, err
	}
	m.buffer, m.length, err = m.writer.transfer()
	if err != nil {
		return nil, err
	}
	m.writer.destroy()
	f.phase = "scene copy: resolve full name"
	if err = s.search.setReference(f.key); err != nil {
		return nil, err
	}
	f.phase = "scene copy: reload and link"
	data := m.buffer.data[:m.length:m.length]
	header, walk, err := s.loadKFMemory(a, data)
	if err != nil {
		return nil, err
	}
	f.phase = "scene copy: retain first root"
	if !s.closed || !s.avRootsRead || len(s.avRoots) == 0 {
		return nil, unsupportedCurrent("scene copy: first root slot is missing")
	}
	selected := CurrentControllerSequenceReference{sequence: s.avRoots[0].value.sequence}
	if !s.avRoots[0].value.isNull() && selected.IsNull() {
		return nil, unsupportedCurrent("KF copy has no sequence header")
	}
	if err = s.kfCallerTemp.Set(selected); err != nil {
		return nil, err
	}

	if !selected.IsNull() {
		m.source = currentKFSourceView(bytes.Clone(data), f.key, header, walk, 0, m.outerOutput)
	}
	f.phase = "scene copy: free buffer"
	if err = m.buffer.free(); err != nil {
		return nil, err
	}
	f.phase = "scene copy: retain inner result"
	if err = m.innerOutput.Set(s.kfCallerTemp.Borrow()); err != nil {
		return nil, err
	}
	f.phase = "scene copy: release local reference"
	if err = s.kfCallerTemp.Clear(); err != nil {
		return nil, err
	}
	f.phase = "scene copy: destroy stream"
	if err = s.destroySourceStream(); err != nil {
		return nil, err
	}
	f.phase = "scene copy: restore input reference"
	if _, err = a.issuer.replaceSourceFileReference(f.previousReference); err != nil {
		return nil, err
	}
	f.referenceSet = false
	f.phase = "scene copy: retain result"
	if err = m.outerOutput.Set(m.innerOutput.Borrow()); err != nil {
		return nil, err
	}
	f.phase = "scene copy: release inner result"
	if err = m.innerOutput.Clear(); err != nil {
		return nil, err
	}
	return m.source, nil
}
