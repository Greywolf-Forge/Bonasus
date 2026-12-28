// SPDX-License-Identifier: MIT
package nap

type currentImportMarker struct{ marker byte }

type CurrentImportIdentity struct{ marker *currentImportMarker }

func (id CurrentImportIdentity) IsNull() bool { return id.marker == nil }

func newCurrentImportIdentity() CurrentImportIdentity {
	return CurrentImportIdentity{marker: new(currentImportMarker)}
}

func (i *CurrentImport) Identity() CurrentImportIdentity {
	if i == nil {
		return CurrentImportIdentity{}
	}
	return i.identity
}
