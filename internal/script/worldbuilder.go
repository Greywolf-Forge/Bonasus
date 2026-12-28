//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
#include <stdlib.h>
*/
import "C"

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/session"
)

//go:embed worldbuilder.py
var worldBuilder string

type ScenarioMetadata = session.ScenarioMetadata

func (r *Runtime) ReadScenario(path string) (ScenarioMetadata, error) {
	return r.ReadSelectedScenario(path, nil)
}

func (r *Runtime) ReadSelectedScenario(path string, expected *[32]byte) (meta ScenarioMetadata, err error) {
	if err = r.ready(); err != nil {
		return
	}
	if r.resolver == 0 || !assets.IsWorldBuilder(path) {
		return meta, errors.New("scenario requires an active catalog and WorldBuilder filename")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return
	}
	source, e := os.Open(path)
	if e != nil {
		return meta, e
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	st, e := source.Stat()
	if e != nil {
		return meta, e
	}
	if !st.Mode().IsRegular() || st.Size() < 0 || st.Size() == math.MaxInt64 {
		return meta, errors.New("scenario requires a regular input file")
	}
	raw, e := io.ReadAll(io.LimitReader(source, st.Size()+1))
	if e != nil {
		return meta, e
	}
	if int64(len(raw)) != st.Size() {
		return meta, fmt.Errorf("scenario changed size while being read: %s", path)
	}
	if expected != nil && sha256.Sum256(raw) != *expected {
		return meta, errors.New("scenario changed after menu selection")
	}
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var out *C.char
	var f C.x5_python_failure
	err = r.uiCall(func() error {
		if C.x5_python_scenario_read_v1(r.handle, name, unsafe.Pointer(unsafe.SliceData(raw)), C.size_t(len(raw)), &out, &f) == 0 {
			return errors.New(C.GoString(&f.message[0]))
		}
		return nil
	})
	if err != nil {
		return
	}
	defer C.free(unsafe.Pointer(out))
	err = json.Unmarshal([]byte(C.GoString(out)), &meta)
	if err != nil {
		return
	}
	meta.Path = path
	if meta.Slots <= 0 || len(meta.Players)/9 != meta.Slots || len(meta.Players)%9 != 0 || len(meta.Names)/5 != meta.Slots || len(meta.Names)%5 != 0 {
		return meta, errors.New("scenario metadata disagrees with SDK player count")
	}
	if meta.Descriptor && (meta.Width < 1 || meta.Height < 1 || meta.Width > math.MaxInt32/meta.Height || meta.Plots != meta.ReadPlots) {
		return meta, errors.New("scenario contains an incomplete or unaddressable map descriptor")
	}
	return
}

func (r *Runtime) ApplyScenario(m ScenarioMetadata, phase string) error {
	if e := r.ready(); e != nil {
		return e
	}
	path, op := C.CString(m.Path), C.CString(phase)
	defer C.free(unsafe.Pointer(path))
	defer C.free(unsafe.Pointer(op))
	var f C.x5_python_failure
	return r.uiCall(func() error {
		if C.x5_scenario_phase_v1(r.handle, path, op, &f) == 0 {
			return errors.New(C.GoString(&f.message[0]))
		}
		return session.Check(r.provider)
	})
}
