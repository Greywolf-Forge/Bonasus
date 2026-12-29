// SPDX-License-Identifier: MIT
package nap

import (
	"strings"

	"bonasusx5/internal/assets"
)

func (a *CurrentAssets) SetPackedTextureRepair(report func(model, leaf, matched string)) {
	a.packedTextureReport = report
}

func (s *currentSourceStream) packedTextureRepair(request string) (string, error) {
	if s.assets == nil || s.assets.packedTextureReport == nil || s.assets.catalog == nil {
		return "", nil
	}
	match, err := s.assets.catalog.PackedTextureSibling(s.filename, request)
	if err != nil || match == "" || len(match) > 259 || admitCurrentSourceFileName(match) != nil {
		return "", err
	}
	return match, nil
}

func (s *currentSourceStream) searchExternalTexture(t *currentSourceTexture) error {
	request := ""
	if t.paletteKeySet {
		request = t.paletteKey
	}
	request, err := s.localTextureExport(request)
	if err != nil {
		return err
	}
	if err := s.search.setRequest(request); err != nil {
		return err
	}
	if err := s.search.reset(); err != nil {
		return err
	}
	var candidate string
	for {
		ok, err := s.search.next(s.issuer, &candidate, 260)
		if err != nil {
			return err
		}
		if !ok {
			break
		}

		if s.palette == nil {
			continue
		}
		found, err := s.palette.lookup(candidate)
		if err != nil {
			return err
		}
		if found == nil {
			continue
		}
		t.paletteKey, t.paletteKeySet = strings.Clone(sourceCString(candidate)), true
		return s.replaceTexture(found)
	}
	if err := s.search.reset(); err != nil {
		return err
	}
	for {
		ok, err := s.search.next(s.issuer, &candidate, 260)
		if err != nil {
			return err
		}
		if !ok {
			match, err := s.packedTextureRepair(request)
			if err != nil {
				return err
			}
			if match == "" {
				t.filePreload = sourceFileNotFound
				return nil
			}
			candidate = match
			if s.palette != nil {
				found, err := s.palette.lookup(candidate)
				if err != nil {
					return err
				}
				if found != nil {
					t.paletteKey, t.paletteKeySet = candidate, true
					return s.replaceTexture(found)
				}
			}
			s.assets.packedTextureReport(s.filename, request, match)
			break
		}
		if s.assets == nil {
			return unsupportedCurrent("SOURCE external Exists has no current catalog owner for %q", candidate)
		}
		present, err := s.issuer.sourceFileExists(s.assets.catalog, candidate)
		if err != nil {
			return err
		}
		if present {
			break
		}
	}
	t.paletteKey, t.paletteKeySet = strings.Clone(sourceCString(candidate)), true

	if err := s.palette.insert(t.paletteKey, t); err != nil {
		return err
	}

	return s.issuer.insertCurrentSourceTexture(t.paletteKey, t)
}

func localTexturePrefix(request string) bool {
	return strings.HasPrefix(request, "//") || strings.HasPrefix(request, "\\\\")
}

func (s *currentSourceStream) localTextureExport(request string) (string, error) {
	var leaf string
	prefixed := localTexturePrefix(request)
	if prefixed {
		leaf = request[2:]
	} else {
		var ok bool
		leaf, ok = assets.ExportedDriveBasenameASCII(request)
		if !ok {
			return request, nil
		}
	}
	if s.assets == nil || s.assets.catalog == nil || s.search == nil || s.search.reference == "" ||
		!strings.HasSuffix(strings.ToLower(s.filename), ".nif") ||
		len(leaf) <= 4 || !strings.HasSuffix(strings.ToLower(leaf), ".dds") || strings.ContainsAny(leaf, "/\\:\x00*?<>|\"") {
		return request, nil
	}
	sibling := s.search.reference + leaf
	if len(sibling) > 259 || admitCurrentSourceFileName(sibling) != nil {
		return request, nil
	}
	_, found, err := s.assets.catalog.LookupSourceEntry(sibling)
	if err != nil {
		return request, err
	}
	if found {
		return sibling, nil
	}
	if prefixed || s.issuer == nil {
		return request, nil
	}
	dir := s.issuer.sharedSourceDirectory()
	if dir == "" {
		return request, nil
	}
	shared, err := makeCurrentSourceFileName(currentSourceFileName{directory: dir, base: leaf}, "")
	if err != nil {
		return request, err
	}
	if err := admitCurrentSourceFileName(shared); err != nil {
		return request, err
	}
	if _, found, err = s.assets.catalog.LookupSourceEntry(shared); err != nil || !found {
		return request, err
	}
	return shared, nil
}
