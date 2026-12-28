// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/assets"
)

func (p *EffectIssuer) LoadKFM(c *assets.Catalog, name string) (*KFMManager, error) {
	requested := sourceCString(name)
	streamName := requested[:min(len(requested), 259)]
	reader, source, err := p.openCurrentSourceFile(c, streamName)
	if err != nil {
		return nil, err
	}
	data, reference, err := sourceBytesFromReader(reader, source)
	if err != nil {
		return nil, err
	}
	manager, err := DecodeKFM(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", requested, err)
	}
	manager.AssetRef = reference
	manager.RequestedFile = requested

	if at := strings.LastIndexByte(streamName, '\\'); at >= 0 {
		directory := streamName[:at+1]
		manager.currentSourceDirectory = &directory
	}
	return manager, nil
}

func (m *KFMManager) InitializeCurrentActorSourcePath() error {
	if m == nil || m.RequestedFile == "" {
		return errors.New("CURRENT KFM actor path has no requested source filename")
	}
	directory, err := CurrentActorSourceDirectory(m.RequestedFile)
	if err != nil {
		return err
	}
	m.currentSourceDirectory = &directory
	return nil
}

func CurrentActorSourceDirectory(requested string) (string, error) {
	parts, err := splitCurrentSourceFileName(requested)
	if err != nil {
		return "", err
	}
	directory := parts.drive + parts.directory
	return directory[:min(len(directory), 259)], nil
}

func (m *KFMManager) CurrentKFResource(id uint16) (name string, nonnull bool, err error) {
	if m == nil {
		return "", false, errors.New("CURRENT KF request has no KFM manager")
	}
	sequence, err := m.Action(id)
	if errors.Is(err, ErrAbsentAction) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	if sequence.File == "" {
		return "", false, unsupportedCurrent("CURRENT KF definition %d has no qualified filename pointer", id)
	}
	token := sourceCString(sequence.File)
	if strings.ContainsRune(token, ':') || strings.HasPrefix(token, "\\\\") {
		return token, true, nil
	}
	if m.currentSourceDirectory == nil {
		return "", false, nil
	}
	name, err = currentKFMRelativeResource(*m.currentSourceDirectory, token)
	return name, err == nil, err
}

func currentKFMRelativeResource(directory, token string) (string, error) {
	directory = sourceCString(directory)
	directory = directory[:min(len(directory), 259)]
	token = sourceCString(token)
	for strings.Contains(token, "..\\") {
		token = token[3:]
		at := strings.LastIndexByte(directory, '\\')
		if at >= 0 && at == len(directory)-1 && len(directory) > 3 {
			directory = directory[:at]
			at = strings.LastIndexByte(directory, '\\')
		}
		if at < 0 {

			return "", unsupportedCurrent("KF parent path requires a backslash in the base path")
		}
		directory = directory[:at+1]
	}
	return directory + token, nil
}
