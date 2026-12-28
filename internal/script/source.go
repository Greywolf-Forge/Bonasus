//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
)

type moduleResolver struct {
	catalog *assets.Catalog
	runtime *Runtime
}

func scriptCacheDirectory() string {
	dir := os.Getenv("X5_SCRIPT_CACHE")
	if !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Clean(dir)
}

func (r *Runtime) boundCatalog() *assets.Catalog {
	if r.resolver == 0 {
		return nil
	}
	return r.resolver.Value().(moduleResolver).catalog
}

func (r *Runtime) BindAssets(catalog *assets.Catalog) error {
	if err := r.ready(); err != nil {
		return err
	}
	if catalog == nil || r.resolver != 0 {
		return errors.New("missing or already installed Python asset catalog")
	}

	documents := C.CString(catalog.DocumentsDirectory())
	defer C.free(unsafe.Pointer(documents))
	cache := C.CString(scriptCacheDirectory())
	defer C.free(unsafe.Pointer(cache))
	fingerprint := C.CString(r.loaderDigest)
	defer C.free(unsafe.Pointer(fingerprint))
	token := cgo.NewHandle(moduleResolver{catalog, r})
	var fail C.x5_python_failure
	if C.x5_python_bind_v1(r.handle, C.uintptr_t(token), documents, cache, fingerprint, &fail) == 0 {
		token.Delete()
		return errors.New(C.GoString(&fail.message[0]))
	}
	r.resolver = token
	r.noIntroMovie = catalog.NoIntroMovie()
	r.scriptErrorPopups = catalog.ScriptErrorPopups()
	return nil
}

func (r *Runtime) Import(module string) error {
	if err := r.ready(); err != nil {
		return err
	}
	if r.resolver == 0 || module == "" || strings.ContainsRune(module, 0) {
		return errors.New("missing Python finder or module name")
	}
	name := C.CString(module)
	defer C.free(unsafe.Pointer(name))
	var fail C.x5_python_failure
	return r.uiCall(func() error {
		if C.x5_python_import_v1(r.handle, name, &fail) == 0 {
			return errors.New(C.GoString(&fail.message[0]))
		}
		return nil
	})
}

//export x5_go_python_source
func x5_go_python_source(token C.uintptr_t, name *C.char, out *C.x5_python_source) (result C.int) {
	defer func() {
		if why := recover(); why != nil {
			out.failure = C.CString(fmt.Sprintf("Python VFS callback: %v", why))
			result = -1
		}
	}()
	resolver := cgo.Handle(token).Value().(moduleResolver)
	f, source, err := resolver.catalog.PythonModule(C.GoString(name))
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		out.failure = C.CString(err.Error())
		return -1
	}
	data, readErr := io.ReadAll(f)
	if err := errors.Join(readErr, f.Close()); err != nil {
		out.failure = C.CString(err.Error())
		return -1
	}
	origin := source.Layer + "/" + source.Path
	if source.Archive != "" {
		origin = source.Layer + "/" + source.Archive + "!/" + source.Path
	}
	data, changed, err := resolver.runtime.provider.PortScript(data)
	if err != nil {
		out.failure = C.CString(fmt.Sprintf("%s: %v", origin, err))
		return -1
	}
	if changed {
		if _, err := fmt.Fprintf(resolver.runtime.debugLog, "Applied GameCore script port to %s\n", origin); err != nil {
			out.failure = C.CString(err.Error())
			return -1
		}
	}
	out.origin = C.CString(origin)
	out.data = C.CBytes(data)
	out.size = C.size_t(len(data))
	return 1
}
