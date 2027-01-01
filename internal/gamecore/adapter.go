//go:build bts319 && x5modules && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package gamecore

/*
#cgo linux LDFLAGS: -Wl,--export-dynamic-symbol=x5_host_fenv_slot
#include <stddef.h>
#include <stdlib.h>
#include "abi.h"
const char *x5_adapter_pin_v1(const char *, unsigned *);
int x5_adapter_load_v1(unsigned, x5_file, char *, size_t);
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unsafe"
)

var resident struct {
	sync.Mutex
	adapter string
}

func BindProfileAdapter(rules string) error {
	pair := identifyRules(rules)
	if pair.operations&(applicationOperation|campaignOperation) == 0 {
		return fmt.Errorf("no player profile for rules DLL %s", rules)
	}
	return bindAdapter(pair)
}

func ProfileAdapterReady() bool {
	resident.Lock()
	defer resident.Unlock()
	return resident.adapter != ""
}

func openAdapter(pair rulesPair) (*os.File, C.uint, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, 0, err
	}
	return openAdapterAt(filepath.Join(filepath.Dir(exe), "adapters"), pair)
}

func openAdapterAt(directory string, pair rulesPair) (*os.File, C.uint, error) {
	var id C.uint
	name := C.CString(pair.adapter)
	pin := C.x5_adapter_pin_v1(name, &id)
	C.free(unsafe.Pointer(name))
	if pin == nil {
		return nil, 0, fmt.Errorf("unavailable SDK adapter %q", pair.adapter)
	}
	path := filepath.Join(directory, adapterFile(pair.adapter))
	f, err := openAdapterFile(path)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("SDK adapter must be a regular file")
	}
	if err == nil {
		var digest string
		digest, err = hashFile(f)
		if err == nil && digest != C.GoString(pin) {
			err = fmt.Errorf("unqualified SDK adapter %s SHA-256 %s", path, digest)
		}
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, id, nil
}

func checkAdapter(pair rulesPair) error {
	f, _, err := openAdapter(pair)
	if err != nil {
		return err
	}
	return f.Close()
}

func localAdapterPin(pair rulesPair) (string, error) {
	f, _, err := openAdapter(pair)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return hashFile(f)
}

func bindAdapter(pair rulesPair) error {
	resident.Lock()
	defer resident.Unlock()
	if resident.adapter != "" {
		if resident.adapter != pair.adapter {
			return fmt.Errorf("cannot change live SDK adapter %s to %s without restarting", resident.adapter, pair.adapter)
		}
		return nil
	}
	f, id, err := openAdapter(pair)
	if err != nil {
		return err
	}
	defer f.Close()

	fd, err := residentImage(f)
	if err != nil {
		return err
	}
	var diag [512]C.char
	if C.x5_adapter_load_v1(id, C.x5_file(fd), &diag[0], C.size_t(len(diag))) == 0 {
		return fmt.Errorf("SDK adapter %s: %s", pair.adapter, C.GoString(&diag[0]))
	}
	resident.adapter = pair.adapter
	return nil
}
