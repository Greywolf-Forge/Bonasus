// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"path/filepath"
	"strings"
)

func (a *CurrentAssets) UnsupportedCloneController(path string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".nif") {
		return "", nil
	}
	if a == nil || a.issuer == nil || a.catalog == nil {
		return "", errors.New("missing CURRENT catalog for optional visual")
	}
	r, src, err := a.issuer.openCurrentSourceFile(a.catalog, path)
	if err != nil {
		return "", err
	}
	data, err := readSourceFile(r, src.Size)
	if err = errors.Join(err, r.Close()); err != nil {
		return "", err
	}
	return unsupportedCloneController(data)
}

func unsupportedCloneController(data []byte) (string, error) {
	header, err := decodeCurrentSourceHeader(data)
	if err != nil {
		return "", err
	}
	if header.HasInlineRecordTypes {
		walk, err := WalkNIFRecords(data, header)
		if err != nil {
			return "", err
		}
		for _, record := range walk.Records {
			if record.Type == "NiGeomMorpherController" {
				return record.Type, nil
			}
		}
	}
	for _, idx := range header.RecordTypeIndices {

		if kind := header.RecordTypeTable[idx]; kind == "NiGeomMorpherController" {
			return kind, nil
		}
	}
	return "", nil
}
