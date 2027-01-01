//go:build bts319 && x5modules && (linux || (windows && and1091)) && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include <stdint.h>
#include <stdlib.h>
#include "bridge.h"
int x5_define_kind_v1(void *,void *,char *, x5_failure *);
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"runtime/cgo"
	"strings"
	"unsafe"
)

//export x5_read_asset_v1
func x5_read_asset_v1(owner C.uintptr_t, name *C.char, length C.uint32_t, limit C.uint64_t, out *unsafe.Pointer, size *C.uint64_t) C.int {
	host := cgo.Handle(owner).Value().(*services)
	if host.tid != platform.ThreadID() || name == nil || length == 0 || length > math.MaxInt32 || limit >= math.MaxInt64 || host.catalog == nil {
		host.fail(errors.New("invalid native asset request"))
		return -1
	}
	path := C.GoStringN(name, C.int(length))
	path = strings.ReplaceAll(path, "\\", "/")
	if head, tail, ok := strings.Cut(path, "/"); ok && strings.EqualFold(head, "Assets") {
		path = tail
	}
	f, src, err := host.catalog.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		if host.trace != nil {
			fmt.Fprintf(host.trace, "asset missing %q\n", path)
		}
		return 0
	}
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(f, int64(limit)+1))
		err = errors.Join(err, f.Close())
	}
	if err == nil && uint64(len(data)) > uint64(limit) {
		err = errors.New("exceeds reader budget")
	}
	if err != nil {
		err = fmt.Errorf("read native asset %q: %w", path, err)
		host.fail(err)

		fmt.Fprintln(os.Stderr, err)
		return -1
	}
	host.sources = append(host.sources, src)
	if host.trace != nil {
		fmt.Fprintf(host.trace, "asset %s %s (%d)\n", src.Layer, src.Path, len(data))
	}
	*out = C.CBytes(data)
	*size = C.uint64_t(len(data))
	return 1
}

func init() {
	nativeDefineTypes = func(p gamecore.Provider, keys map[string]string) error {
		if !p.UsesTaggedSetup() {
			return nil
		}
		for key := range keys {
			k := C.CString(key)
			var f C.x5_failure
			kind := C.x5_define_kind_v1(p.Handle, p.Base, k, &f)
			C.free(unsafe.Pointer(k))
			if kind < 0 {
				return errors.New(C.GoString(&f.text[0]))
			}
			keys[key] = [...]string{"", "int", "string", "other", "float"}[kind]
		}
		return nil
	}
}

//export x5_mod_file_v1
func x5_mod_file_v1(owner C.uintptr_t, name *C.char) C.int {
	host := cgo.Handle(owner).Value().(*services)
	if host.tid != platform.ThreadID() || host.closed || !host.opened || host.catalog == nil || name == nil {
		host.fail(errors.New("invalid mod file request"))
		return 0
	}
	found, err := host.catalog.HasModFile(C.GoString(name))
	if err != nil {
		host.fail(err)
		return 0
	}
	return truth(found)
}

//export x5_mod_entries_v1
func x5_mod_entries_v1(owner C.uintptr_t, name *C.char, length *C.size_t) *C.char {
	host := cgo.Handle(owner).Value().(*services)
	if host.tid != platform.ThreadID() || host.closed || !host.opened || host.catalog == nil || name == nil || length == nil {
		host.fail(errors.New("invalid mod directory request"))
		return nil
	}
	entries, err := host.catalog.ModEntries(C.GoString(name))
	if err != nil {
		host.fail(err)
		return nil
	}
	var b strings.Builder
	for _, entry := range entries {
		if entry.IsDir() {
			b.WriteByte('d')
		} else {
			b.WriteByte('f')
		}
		b.WriteString(entry.Name())
		b.WriteByte(0)
	}
	*length = C.size_t(b.Len())
	return C.CString(b.String())
}
