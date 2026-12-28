// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentSourceSearchPath struct {
	cursor    uint32
	request   string
	reference string
	destroyed bool
}

func newCurrentSourceSearchPath() *currentSourceSearchPath {
	return &currentSourceSearchPath{}
}

func (s *currentSourceSearchPath) live() error {
	if s == nil || s.destroyed {
		return errors.New("SOURCE NiSearchPath has no live receiver")
	}
	return nil
}

func (s *currentSourceSearchPath) reset() error {
	if err := s.live(); err != nil {
		return err
	}
	s.cursor = 0
	return nil
}

func (s *currentSourceSearchPath) setRequest(request string) error {
	if err := s.live(); err != nil {
		return err
	}
	request = sourceCString(request)
	s.request = request[:min(len(request), 259)]
	return nil
}

func (s *currentSourceSearchPath) setReference(reference string) error {
	if err := s.live(); err != nil {
		return err
	}
	reference = sourceCString(reference)
	if reference == "" {
		s.reference = ""
		return nil
	}
	parts, err := splitCurrentSourceFileName(reference)
	if err != nil {
		return err
	}
	parts.base, parts.extension = "", ""
	directory, err := makeCurrentSourceFileName(parts, "")
	if err != nil {
		return err
	}
	s.reference = directory
	return nil
}

func (p *EffectIssuer) sharedSourceDirectory() string {
	p.sourceFiles.mu.Lock()
	defer p.sourceFiles.mu.Unlock()
	shared := sourceCString(p.sourceFiles.sharedDirectory)
	return shared[:min(len(shared), 255)]
}

func (s *currentSourceSearchPath) next(issuer *EffectIssuer, output *string, count uint32) (bool, error) {
	if err := s.live(); err != nil {
		return false, err
	}
	parts, err := splitCurrentSourceFileName(s.request)
	if err != nil {
		return false, err
	}
	if s.cursor > 4 {
		return false, nil
	}
	next, suffix := parts, ""
	switch s.cursor {
	case 0:
	case 1:
		next.drive, next.directory = "", ""
	case 2:
		next.drive, next.directory = "", s.reference[:min(len(s.reference), 255)]
		suffix = parts.directory
	case 3:
		next.drive, next.directory = "", s.reference[:min(len(s.reference), 255)]
	case 4:
		if issuer == nil {
			return false, errors.New("SOURCE NiSearchPath shared directory has no process issuer")
		}
		shared := issuer.sharedSourceDirectory()
		if shared == "" {
			return false, nil
		}
		next.drive, next.directory = "", shared
	}
	if count != 260 {
		return false, unsupportedCurrent("SOURCE NiSearchPath output count %d has no qualified makepath receiver", count)
	}
	if output == nil {
		return false, errors.New("SOURCE NiSearchPath has no output destination")
	}
	candidate, err := makeCurrentSourceFileName(next, suffix)
	if err != nil {
		return false, err
	}
	*output = candidate
	s.cursor++
	return true, nil
}

func (s *currentSourceSearchPath) destroy() error {
	if err := s.live(); err != nil {
		return err
	}
	s.destroyed = true
	return nil
}
