// SPDX-License-Identifier: MIT
package nap

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"bonasusx5/internal/assets"
)

type CurrentKFSource struct {
	cacheCell *currentAssetsCacheCell
	File      *KFFile
	Sequence  *KFSequence
	Reference AssetRef
	Path      string
	RootIndex uint32

	sourceData []byte
	root       *CurrentControllerSequenceSlot
	pending    *CurrentKFAcquisitionError
}

func (s *CurrentKFSource) BorrowSequence() CurrentControllerSequenceReference {
	if s == nil {
		return CurrentControllerSequenceReference{}
	}
	return s.root.Borrow()
}

func (s *CurrentKFSource) ReleaseRoot() error {
	if s == nil || s.root == nil {
		return unsupportedCurrent("CURRENT KF has no acquired physical Sequence owner")
	}
	if s.pending != nil {
		return unsupportedCurrent("interrupted KF acquisition requires its retained native frame")
	}
	return s.root.Clear()
}

func (p *EffectIssuer) LoadKFSourceBytes(data []byte, path string, rootIndex uint32) (*CurrentKFSource, error) {
	if p == nil || p.next.Load() < 1 {
		return nil, errors.New("SOURCE KF construction has no initialized process issuer")
	}
	if len(data) == 0 {
		return nil, errors.New("SOURCE KF construction requires retained bytes")
	}
	header, err := DecodeNIFContainerHeader(data)
	if err != nil {
		return nil, err
	}
	if !isCurrentKFSourceVersion(header.VersionCode) || header.HasInlineRecordTypes {
		return nil, unsupportedCurrent("SOURCE KF requires its qualified 10.0.1.0, 10.1.0.0, 10.2.0.0 or 20.0.0.4 factory/Load ABI")
	}
	if len(header.RecordTypeIndices) != int(header.RecordCount) {
		return nil, errors.New("SOURCE KF factory table has inconsistent record count")
	}
	stream, err := newCurrentSourceStream(p, nil, header)
	if err != nil {
		if stream != nil {
			return nil, &CurrentSourceCleanupError{cause: err, stream: stream}
		}
		return nil, err
	}
	stream.kfSource = true
	if _, _, err := stream.constructRecords(header); err != nil {
		return stream.abandonKFSource(err)
	}
	return stream.finishKFSource(data, path, header, rootIndex)
}

func LoadCurrentKF(catalog *assets.Catalog, issuer *EffectIssuer, kfmPath string, selected KFMSequence) (*CurrentKFSource, error) {
	if catalog == nil || issuer == nil {
		return nil, errors.New("SOURCE KF path acquisition requires catalog and process issuer")
	}
	path := RelativeResource(kfmPath, selected.File)
	data, ref, err := sourceBytes(catalog, path)
	if err != nil {
		return nil, err
	}
	result, err := issuer.LoadKFSourceBytes(data, path, selected.Root)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if result != nil {
		result.Reference, result.File.AssetRef = ref, ref
	}
	return result, nil
}

func (s *currentSourceStream) abandonKFSource(cause error) (*CurrentKFSource, error) {
	if err := s.cleanup(); err != nil {
		return nil, &CurrentSourceCleanupError{cause: errors.Join(cause, err), stream: s}
	}
	if err := s.cleanupSourceRoots(); err != nil {
		return nil, &CurrentSourceCleanupError{cause: errors.Join(cause, err), stream: s}
	}
	return nil, cause
}

func (s *currentSourceStream) finishKFSource(data []byte, path string, header NIFContainerHeader, rootIndex uint32) (*CurrentKFSource, error) {
	walk, err := walkNIFRecordsSource(data, header, s)
	if err != nil {
		return s.abandonKFSource(err)
	}
	if err := s.linkKFRecords(data, path, header, walk, AssetRef{}); err != nil {
		return s.abandonKFSource(err)
	}

	if err := s.cleanup(); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: s}
	}
	return s.selectKFSource(data, path, header, walk, rootIndex)
}

func (s *currentSourceStream) linkKFRecords(data []byte, path string, header NIFContainerHeader, walk NIFRecordWalk, ref AssetRef) error {
	s.qualifySequenceTails(path, walk)
	scene := false
	for j := range s.records {
		if !isCurrentKFSourceKind(s.records[j].kind, s.version) {
			scene = true
			break
		}
	}
	if !scene {
		return s.linkRecords(nil)
	}
	geometry, err := geometryFromWalk(data, header, walk, true)
	if err != nil {
		return err
	}
	rig, err := geometry.prepareRig(data)
	if err != nil {
		return err
	}
	rig.sourcePath = path
	nodes := make(map[int]*plotCurrentAV)
	skins := make(map[int]*currentSkinState)
	for j := range s.records {
		record := &s.records[j]
		if record.av != nil {
			nodes[j] = record.av
		}
		if record.skin != nil {
			skins[j] = record.skin
		}
	}
	var factory CurrentRuntimeFactory
	var clock *InlineTimeCache
	if a := s.assets; a != nil {
		clock = a.clock
		if a.runtimeResolver != nil {
			view := CurrentSourceView{stream: s, rig: rig, Path: path, Data: data, Header: header, Walk: &rig.geometry.Walk}
			if ref.SHA256 == "" {
				ref.SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
			}
			ops, err := a.runtimeResolver(view, ref)
			if err != nil {
				return err
			}
			ops, err = checkedCurrentAssetRuntime(ops)
			if err != nil {
				return err
			}
			factory = ops.Source
		}
	}
	tree := s.issuer.NewCurrentTree(clock)
	if a := s.assets; a != nil {
		tree.graphicsRandom, tree.pathBankProcess = a.graphicsRandom, a.pathBankProcess
	}
	_, err = tree.importRigSkins(rig, factory, nodes, skins, CurrentSourceCallerDefault, s)
	return err
}

func (s *currentSourceStream) selectKFSource(data []byte, path string, header NIFContainerHeader, walk NIFRecordWalk, rootIndex uint32) (*CurrentKFSource, error) {
	if !s.closed || !s.avRootsRead {
		return nil, errors.New("SOURCE KF selection precedes complete stream Load and table cleanup")
	}
	var selected CurrentControllerSequenceReference

	if uint64(rootIndex) < uint64(len(s.avRoots)) {
		selected.sequence = s.avRoots[rootIndex].value.sequence
	}
	if err := s.kfCallerTemp.Set(selected); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: s}
	}
	output := new(CurrentControllerSequenceSlot)
	if err := output.Set(s.kfCallerTemp.Borrow()); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: s, unpublishedKF: output}
	}

	if err := s.kfCallerTemp.Clear(); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: s, unpublishedKF: output}
	}
	if err := s.cleanupSourceRoots(); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: s, unpublishedKF: output}
	}
	if selected.IsNull() {
		return nil, nil
	}
	return currentKFSourceView(data, path, header, walk, rootIndex, output), nil
}

func currentSequenceFileView(header NIFContainerHeader, walk NIFRecordWalk) *KFFile {
	file := &KFFile{Version: header.Version, VersionCode: header.VersionCode,
		FooterEnd: walk.FooterEnd, Records: make([]KFRecord, len(walk.Records)), Roots: make([]int32, len(walk.Roots))}
	for j, root := range walk.Roots {
		file.Roots[j] = root.Value
	}
	for j := range walk.Records {
		record := &walk.Records[j]
		if record.Animation != nil {
			file.Records[j] = *record.Animation
		}
		file.Records[j].Type = record.Type
		file.Records[j].Version = header.VersionCode
		file.Records[j].Start, file.Records[j].End = record.Start, record.End
		file.Records[j].References = record.References
	}
	return file
}

func currentKFSourceView(data []byte, path string, header NIFContainerHeader, walk NIFRecordWalk, rootIndex uint32, output *CurrentControllerSequenceSlot) *CurrentKFSource {
	file := currentSequenceFileView(header, walk)
	ref := AssetRef{SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	file.AssetRef = ref
	return &CurrentKFSource{
		File: file, Sequence: file.Records[file.Roots[rootIndex]].Sequence,
		Reference: ref, Path: path, RootIndex: rootIndex, sourceData: data, root: output,
	}
}
