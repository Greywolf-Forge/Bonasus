//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
	"strings"
)

func SpeakerName(p gamecore.Provider, index int64) (string, bool, error) {
	if err := Check(p); err != nil {
		return "", false, err
	}
	host := activeClient.Load().host
	rows, err := host.speakerRows()
	if err != nil {
		return "", false, err
	}
	if index < 0 || index >= int64(len(rows)) {
		return "", false, nil
	}
	raw, err := host.codePage.Encode(rows[index])
	return raw, true, err
}

func (host *services) speakerRows() ([]string, error) {
	if host.speakers == nil && host.speakerErr == nil {
		host.speakers, host.speakerErr = audio.ReadSpeakerConfigs(host.catalog, host.codePage)
	}
	if host.speakerErr != nil {
		return nil, host.speakerErr
	}
	return host.speakers.Names, nil
}

type SpeakerSelection struct {
	Startup, Pending string
	Changes          uint64
}

func SetSpeakerConfig(p gamecore.Provider, profile *userprofile.Profile, value string, narrow bool) error {
	if err := Check(p); err != nil {
		return err
	}
	host := activeClient.Load().host
	if !narrow {
		raw, err := host.codePage.Encode(value)
		if err != nil {
			return err
		}
		value = raw
	}
	value, _, _ = strings.Cut(value, "\x00")
	rows, err := host.speakerRows()
	if err != nil {
		return err
	}

	for _, row := range rows[:min(len(rows), 15)] {
		raw, err := host.codePage.Encode(row)
		if err != nil {
			return err
		}
		if raw == value {
			host.initSpeaker(profile.Speaker)
			profile.Speaker = value
			host.speakerSelection.Pending = value
			host.speakerSelection.Changes++
			return nil
		}
	}
	return nil
}
func (host *services) initSpeaker(raw string) {
	if host.speakerSelection == nil {
		host.speakerSelection = &SpeakerSelection{Startup: raw, Pending: raw}
	}
}
