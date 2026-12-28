package audio

import (
	"errors"
	"fmt"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

type SpeakerConfigs struct {
	Source assets.Source
	Names  []string
}

func ReadSpeakerConfigs(vfs *assets.Catalog, cp xmlhost.CodePage) (*SpeakerConfigs, error) {
	if vfs == nil {
		return nil, errors.New("no asset catalog for AudioDefines")
	}
	var c xmlhost.Cursor
	if e := c.LoadWithCodePage(vfs, "XML/Audio/AudioDefines.xml", cp); e != nil {
		return nil, e
	}
	if c.Tag() != "AudioDefines" || c.ChildrenByTag("SpeakerConfigs") != 1 || !c.ChildByTag("SpeakerConfigs") {
		return nil, errors.New("AudioDefines requires one SpeakerConfigs group")
	}
	rows := &SpeakerConfigs{Source: c.Source}
	if !c.Child() {
		return rows, nil
	}
	for {
		if !c.IsComment() {
			if c.Tag() != "SpeakerConfig" {
				return nil, fmt.Errorf("unexpected %s inside SpeakerConfigs", c.Tag())
			}
			rows.Names = append(rows.Names, c.Text())
		}
		if !c.Next() {
			return rows, nil
		}
	}
}
