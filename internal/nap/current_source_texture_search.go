// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"

	"bonasusx5/internal/assets"
)

func (a *CurrentAssets) SetPackedTextureRepair(report func(model, leaf, matched string)) {
	a.packedTextureReport = report
}

func (s *currentSourceStream) repairExternalTexture(request string) (string, error) {
	a := s.assets
	if a == nil || a.catalog == nil {
		return "", nil
	}
	if a.packedTextureReport != nil {
		match, err := a.catalog.PackedTextureSibling(s.filename, request)
		if err != nil {
			return "", err
		}
		if match != "" && len(match) <= 259 && admitCurrentSourceFileName(match) == nil {
			a.packedTextureReport(s.filename, request, match)
			return match, nil
		}
	}
	return ExtendedTextureReference(a.catalog, s.filename, request, a.extendedNAP)
}

func ExtendedTextureReference(catalog *assets.Catalog, model, request string, report func(string)) (string, error) {
	if report == nil || catalog == nil || len(request) > 259 {
		return "", nil
	}
	match, err := catalog.NamedTextureSibling(model, request)
	if err != nil {
		return "", err
	}
	if match == "" {
		match, err = catalog.SameModelTexture(model, request)
		if err != nil {
			return "", err
		}
	}
	if match == "" {
		match, err = verifiedModelTexture(catalog, model, request, report)
		if err != nil {
			return "", err
		}
	}
	if match == "" {
		match, err = catalog.ExportedArtTexture(model, request)
		if err != nil {
			return "", err
		}
	}
	if match == "" {

		trimmed := strings.TrimRight(request, "\t\r\n")
		if trimmed == request || !strings.ContainsAny(trimmed, "/\\") ||
			!strings.HasSuffix(strings.ToLower(trimmed), ".dds") || admitCurrentSourceFileName(trimmed) != nil {
			return "", nil
		}
		file, found, err := catalog.LookupSourceEntry(trimmed)
		if err != nil || !found || !strings.EqualFold(strings.ReplaceAll(file.Path, "\\", "/"), strings.ReplaceAll(trimmed, "\\", "/")) {
			return "", err
		}
		match = trimmed
	}
	if len(match) > 259 || admitCurrentSourceFileName(match) != nil {
		return "", nil
	}
	report(fmt.Sprintf("Bonasus extension resolved missing texture %q in %q at %q", request, model, match))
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
			match, err := s.repairExternalTexture(request)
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
