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
	"path"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/session"
)

func (r *Runtime) WithMap(cat *assets.Catalog, requested string, use func(session.MapSettings) error) error {
	if err := r.ready(); err != nil {
		return err
	}
	if cat == nil || r.boundCatalog() != cat {
		return errors.New("map and interpreter need one active asset profile")
	}
	src, found, err := cat.LookupMap(requested)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("map source not found: " + requested)
	}
	stem := strings.TrimSuffix(path.Base(src.Path), path.Ext(src.Path))
	if err = r.Import(stem); err != nil {
		return err
	}
	return session.WithMap(r.provider, stem, use)
}

func (r *Runtime) WithSavedMap(cat *assets.Catalog, name string, use func() error) error {
	if use == nil {
		return errors.New("missing saved world consumer")
	}
	if e := r.ready(); e != nil {
		return e
	}
	if cat == nil || r.boundCatalog() != cat {
		return errors.New("saved map and interpreter require the same catalog")
	}
	if !assets.IsWorldBuilder(name) {
		source, found, err := cat.LookupMap(name)
		if err != nil {
			return err
		}
		if found {
			stem := strings.TrimSuffix(path.Base(source.Path), path.Ext(source.Path))
			if err = r.Import(stem); err != nil {
				return err
			}
		}
	}
	return session.WithSavedMap(r.provider, cat, name, use)
}

func (r *Runtime) ModuleExists(module string, load bool) (bool, error) {
	if err := r.ready(); err != nil {
		return false, err
	}
	if r.resolver == 0 || strings.ContainsRune(module, 0) {
		return false, errors.New("invalid module lookup")
	}
	name := C.CString(module)
	defer C.free(unsafe.Pointer(name))
	var want, found C.int
	if load {
		want = 1
	}
	var failure C.x5_python_failure
	if C.x5_python_module_exists_v1(r.handle, name, want, &found, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.message[0]))
	}
	return found != 0, nil
}

//export x5_go_progress_text
func x5_go_progress_text(token C.uintptr_t, text *C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if r.ready() != nil || session.ReportProgress(r.provider, C.GoString(text)) != nil {
		return 0
	}
	return 1
}

//export x5_go_map_default
func x5_go_map_default(token C.uintptr_t) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if err := r.ready(); err != nil || len(r.mapFrames) == 0 {
		return 0
	}
	r.mapFrames[len(r.mapFrames)-1] = true
	return 1
}

func (r *Runtime) invokeSDK(module, method string, args unsafe.Pointer, kind session.CallbackKind) (result session.PythonResult, err error) {
	if err = r.ready(); err != nil {
		return
	}
	m, f := C.CString(module), C.CString(method)
	defer C.free(unsafe.Pointer(m))
	defer C.free(unsafe.Pointer(f))
	var called, written C.int
	var value C.int32_t
	var data *C.int32_t
	var count C.size_t
	var failure C.x5_python_failure
	depth := len(r.mapFrames)
	r.mapFrames = append(r.mapFrames, false)
	defer func() { result.Default = r.mapFrames[depth]; r.mapFrames = r.mapFrames[:depth] }()
	invoke := func() error {
		if err := r.finishCall(C.x5_python_invoke_sdk_v1(r.handle, m, f, args, C.int(kind), &called, &written, &value, &data, &count, &failure), &failure); err != nil {
			return fmt.Errorf("Python %s.%s: %w", module, method, err)
		}
		return nil
	}
	err = r.uiCall(func() error {
		if method == "onEvent" && strings.EqualFold(module, "CvEventInterface") {
			return r.cityEvent(args, invoke)
		}
		return invoke()
	})
	defer C.free(unsafe.Pointer(data))
	result.Raised = called < 0
	if err != nil {
		return result, err
	}
	result.Called = called > 0
	result.Written = written != 0
	result.Value = int32(value)
	result.Values = append([]int32(nil), unsafe.Slice((*int32)(unsafe.Pointer(data)), int(count))...)
	return result, nil
}

func (r *Runtime) indexedMapCall(module, method string, kind session.CallbackKind, indexes ...int32) (session.PythonResult, error) {
	if err := r.ready(); err != nil {
		return session.PythonResult{}, err
	}
	if len(indexes) == 0 {
		return r.invokeSDK(module, method, nil, kind)
	}
	var args unsafe.Pointer
	var failure C.x5_python_failure
	if C.x5_map_index_args_v1((*C.int32_t)(unsafe.Pointer(unsafe.SliceData(indexes))), C.size_t(len(indexes)), &args, &failure) == 0 {
		return session.PythonResult{}, errors.New(C.GoString(&failure.message[0]))
	}
	defer C.x5_map_release_args_v1(args)
	return r.invokeSDK(module, method, args, kind)
}

func (r *Runtime) beginDiplomacyArgs(q session.DiplomacyRequest) error {
	values := make([]C.x5_contact_arg, len(q.Arguments))
	for i, a := range q.Arguments {
		values[i].kind = C.int32_t(a.Kind)
		values[i].number = C.int32_t(a.Number)
		values[i].real = C.float(a.Real)
		if a.Kind == 9 || a.Kind == 10 {
			values[i].text = C.CString(a.Text)
			defer C.free(unsafe.Pointer(values[i].text))
			values[i].length = C.size_t(len(a.Text))
		}
	}
	var args unsafe.Pointer
	var f C.x5_python_failure
	if C.x5_contact_args_v1(C.int32_t(q.Comment), unsafe.SliceData(values), C.size_t(len(values)), &args, &f) == 0 {
		return errors.New(C.GoString(&f.message[0]))
	}
	defer C.x5_map_release_args_v1(args)
	result, err := r.invokeSDK("CvDiplomacyInterface", "beginDiplomacy", args, session.VoidCall)
	if err == nil && !result.Called {
		return errors.New("missing diplomacy entry point")
	}
	return err
}
