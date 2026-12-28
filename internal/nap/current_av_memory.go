// SPDX-License-Identifier: MIT
package nap

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

type currentAVMemoryRoundtrip struct {
	key, phase                      string
	previousReference               string
	referenceSet                    bool
	stream                          *currentSourceStream
	writer                          *currentSourceMemoryWriter
	buffer                          *currentSourceMemoryBuffer
	length                          uint32
	local, innerOutput, outerOutput currentSourceRootSlot
	callerLocal                     *CurrentAVSlot
	callerComplete                  bool
	tree                            *CurrentTree
	rig                             *Rig
	origin                          *CurrentImport
	runtime                         CurrentAssetRuntime
	reference                       AssetRef
}

type CurrentAVMemoryAcquisitionError struct {
	cause error
	frame *currentAVMemoryRoundtrip
}

func (e *CurrentAVMemoryAcquisitionError) Error() string {
	if e == nil || e.frame == nil {
		return "CURRENT AV memory acquisition stopped"
	}
	return fmt.Sprintf("CURRENT AV %s stopped at %s: %v", e.frame.key, e.frame.phase, e.cause)
}
func (e *CurrentAVMemoryAcquisitionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
func (e *CurrentAVMemoryAcquisitionError) Phase() string {
	if e == nil || e.frame == nil {
		return ""
	}
	return e.frame.phase
}

func (a *CurrentAssets) loadAVMemory(m *currentAVMemoryRoundtrip, data []byte) error {
	s := m.stream
	header, err := readNIFContainerHeaderAtBase(bufio.NewReader(bytes.NewReader(data)), int64(len(data)), true,
		func(base NIFContainerHeader) error {
			if base.VersionCode != currentKFSourceVersion || base.HasInlineRecordTypes {
				return unsupportedCurrent("SOURCE AV memory Load needs the qualified 20.0.0.4 writer ABI")
			}
			return s.beginLoadOperation(a, base, true)
		})
	if err != nil {
		return err
	}
	if len(header.RecordTypeIndices) != int(header.RecordCount) {
		return errors.New("SOURCE AV memory factory table has inconsistent count")
	}
	constructed, skins, err := s.constructRecords(header)
	if err != nil {
		return err
	}
	walk, err := walkNIFRecordsSource(data, header, s)
	if err != nil {
		return err
	}

	retained := bytes.Clone(data)
	geometry, err := geometryFromWalk(retained, header, walk, true)
	if err != nil {
		return err
	}
	m.rig, err = geometry.prepareSourceRig(retained)
	if err != nil {
		return err
	}
	m.rig.sourcePath = m.key
	m.reference = AssetRef{SHA256: fmt.Sprintf("%x", sha256.Sum256(retained))}
	if a.runtimeResolver != nil {
		ops, resolveErr := a.runtimeResolver(CurrentSourceView{stream: s, rig: m.rig, Path: m.key,
			Data: retained, Header: header, Walk: &m.rig.geometry.Walk}, m.reference)
		if resolveErr != nil {
			return resolveErr
		}
		m.runtime, err = checkedCurrentAssetRuntime(ops)
		if err != nil {
			return err
		}
	}
	m.tree = a.issuer.NewCurrentTree(a.clock)
	m.tree.graphicsRandom, m.tree.pathBankProcess = a.graphicsRandom, a.pathBankProcess

	m.origin, err = m.tree.importRigSkins(m.rig, m.runtime.Source, constructed, skins, CurrentSourceCallerDefault, s)
	if err != nil {
		return err
	}

	return s.cleanup()
}

func (a *CurrentAssets) roundtripAVMemory(m *currentAVMemoryRoundtrip, input CurrentAVReference) error {
	m.phase = "scene copy: save input reference"
	var err error
	m.previousReference, err = a.issuer.replaceSourceFileReference(m.key)
	if err != nil {
		return err
	}
	m.referenceSet = true
	m.phase = "scene copy: create stream"
	m.stream, err = newCurrentSourceStreamOwner(a.issuer)
	if err != nil {
		return err
	}
	s := m.stream
	m.phase = "scene copy: insert root"
	s.avRoots = append(s.avRoots, currentSourceRootSlot{})
	if err = s.avRoots[0].Set(currentSourceRootReference{av: input.node}); err != nil {
		return err
	}
	m.phase = "scene copy: register and serialize"
	m.writer = newCurrentSourceMemoryWriter()
	if err = s.saveRegistered(m.writer); err != nil {
		return err
	}
	m.buffer, m.length, err = m.writer.transfer()
	if err != nil {
		return err
	}
	m.writer.destroy()
	m.phase = "scene copy: resolve full name"
	if err = s.search.setReference(m.key); err != nil {
		return err
	}
	m.phase = "scene copy: reload and link"
	if err = a.loadAVMemory(m, m.buffer.data[:m.length:m.length]); err != nil {
		return err
	}
	m.phase = "scene copy: retain first root"
	if !s.closed || !s.avRootsRead || len(s.avRoots) == 0 {
		return unsupportedCurrent("scene copy: first root slot is missing")
	}
	if err = m.local.Set(s.avRoots[0].value); err != nil {
		return err
	}
	m.phase = "scene copy: free buffer"
	if err = m.buffer.free(); err != nil {
		return err
	}
	m.phase = "scene copy: retain inner result"
	if err = m.innerOutput.Set(m.local.value); err != nil {
		return err
	}
	m.phase = "scene copy: release local reference"
	if err = m.local.Clear(); err != nil {
		return err
	}
	m.phase = "scene copy: destroy stream"
	if err = s.destroySourceStream(); err != nil {
		return err
	}
	m.phase = "scene copy: restore input reference"
	if _, err = a.issuer.replaceSourceFileReference(m.previousReference); err != nil {
		return err
	}
	m.referenceSet = false
	m.phase = "scene copy: retain result"
	if err = m.outerOutput.Set(m.innerOutput.value); err != nil {
		return err
	}
	m.phase = "scene copy: release inner result"
	return m.innerOutput.Clear()
}
