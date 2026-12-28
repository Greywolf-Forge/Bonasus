//go:build bts319 && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/session"
	"encoding/json"
	"errors"
	"io"
	"os"
)

func readGameSetup(path string) (setup session.GameSetup, err error) {
	f, err := os.Open(path)
	if err != nil {
		return setup, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err = d.Decode(&setup); err != nil {
		return setup, err
	}
	if d.Decode(new(any)) != io.EOF {
		return setup, errors.New("expected one JSON setup object")
	}
	return setup, nil
}
