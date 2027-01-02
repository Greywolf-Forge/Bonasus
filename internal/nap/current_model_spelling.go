// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"io"
	"io/fs"

	"bonasusx5/internal/assets"
)

func (a *CurrentAssets) openModelFile(file string) (io.ReadCloser, assets.Source, string, error) {
	reader, src, err := a.issuer.openCurrentSourceFile(a.catalog, file)
	miss, ok := err.(*fs.PathError)
	if !ok || miss.Op != "source-file" || miss.Err != fs.ErrNotExist || a.extendedNAP == nil || admitCurrentSourceFileName(file) != nil {
		return reader, src, "", err
	}
	match, lookup := a.catalog.ModelSpelling(file)
	if lookup != nil {
		return nil, assets.Source{}, "", lookup
	}
	if match == "" || len(match) > 259 || admitCurrentSourceFileName(match) != nil {
		return nil, src, "", err
	}
	reader, src, err = a.issuer.openCurrentIndexedSourceFile(a.catalog, match, true)
	if err != nil {
		return reader, src, "", err
	}
	a.extendedNAP(fmt.Sprintf("Bonasus extension resolved missing model %q at %q by unique model spelling", file, match))
	return reader, src, match, nil
}
