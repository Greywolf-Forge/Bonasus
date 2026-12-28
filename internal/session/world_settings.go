// SPDX-License-Identifier: MIT
package session

import (
	"bytes"
	"encoding/json"
	"errors"
)

type WorldSettings struct {
	World    int32
	Climate  int32
	SeaLevel int32
}

func (w *WorldSettings) UnmarshalJSON(data []byte) error {
	var fields struct {
		World    *int32
		Climate  *int32
		SeaLevel *int32
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		return err
	}
	if fields.World == nil || fields.Climate == nil || fields.SeaLevel == nil {
		return errors.New("WorldSettings requires World, Climate and SeaLevel together")
	}
	*w = WorldSettings{World: *fields.World, Climate: *fields.Climate, SeaLevel: *fields.SeaLevel}
	return nil
}
