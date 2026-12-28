// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentAssets) SourceFileExists(candidate string) (bool, error) {
	if a == nil || a.catalog == nil || a.issuer == nil {
		return false, errors.New("CURRENT source presence lacks its actual assets owner")
	}
	return a.issuer.sourceFileExists(a.catalog, candidate)
}
