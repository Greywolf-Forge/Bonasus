// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

type kfmEnvelope struct {
	version   string
	reader    kfmReader
	byteOrder *uint8
}

func readKFMEnvelopeHeader(data []byte) (kfmEnvelope, error) {
	line, payload, ok := bytes.Cut(data, []byte{'\n'})
	if !ok {
		return kfmEnvelope{}, errors.New("missing KFM header")
	}
	header := string(bytes.TrimSuffix(line, []byte{'\r'}))
	envelope := kfmEnvelope{reader: kfmReader{nifPayload: nifPayload{data: payload}}}
	switch header {
	case ";Gamebryo KFM File Version 1.0", ";Gamebryo KFM File Version 1.2.4b":
	case ";Gamebryo KFM File Version 2.0.0.0b":
	default:
		return kfmEnvelope{}, fmt.Errorf("unsupported KFM sequence grammar %q", header)
	}
	envelope.version = strings.TrimPrefix(header, ";Gamebryo KFM File Version ")
	return envelope, nil
}

func readKFMEnvelope(data []byte) (kfmEnvelope, error) {
	envelope, err := readKFMEnvelopeHeader(data)
	if err != nil {
		return kfmEnvelope{}, err
	}
	if envelope.version == "2.0.0.0b" {
		order, err := envelope.reader.u8()
		if err != nil {
			return kfmEnvelope{}, err
		}
		if order > 1 {
			return kfmEnvelope{}, fmt.Errorf("unsupported KFM byte order %d", order)
		}
		envelope.reader.bigEndian = order == 0
		envelope.byteOrder = &order
	}
	return envelope, nil
}
