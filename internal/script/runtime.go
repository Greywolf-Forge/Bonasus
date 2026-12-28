//go:build bts319 && linux && amd64 && cgo

package script

/*
#cgo CXXFLAGS: -std=c++17 -O1 -g0
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"path/filepath"
	"runtime/cgo"
	"strings"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"io"
	"os"
)

//go:embed input_enums.py
var inputEnums string

//go:embed bonasus_options.py
var bonasusOptions string

//go:embed bootstrap.py
var bootstrap string

//go:embed save_codec.py
var saveCodec string

var profilePaths string

var used atomic.Bool

type Runtime struct {
	noIntroMovie       bool
	brush              *brushWindows
	styles             *theme.Registry
	interfaceClock     gfc.InterfaceClock
	presentMenuScene   func(string) error
	profileHost        *profileHost
	profileToken       cgo.Handle
	provider           gamecore.Provider
	handle             *C.struct_x5_python
	thread             int
	resolver           cgo.Handle
	loaderDigest       string
	translation        cgo.Handle
	mapManager         cgo.Handle
	mapFrames          []bool
	cityTransfers      cityTransfers
	measureText        func(string) (int32, error)
	tabs               *gfc.Owner
	diplomacy          *Conversation
	mainPixelsOwner    *gfc.Owner
	uiActive           bool
	tabService         cgo.Handle
	viewport           *presentation.ViewExchange
	viewService        cgo.Handle
	debugLog, errorLog io.Writer
	scriptErrorPopups  bool
	continueScripts    bool
	scriptErrors       int
	reportingError     bool
	textCatalog        *gametext.Catalog
}

func WithRuntime(p gamecore.Provider, catalog *assets.Catalog, use func(*Runtime) error) error {
	return session.WithPythonRuntimeTerminal(p, func() (gamecore.TerminalState, error) {
		return withRuntime(p, catalog, use)
	})
}

func withRuntime(p gamecore.Provider, catalog *assets.Catalog, use func(*Runtime) error) (terminal gamecore.TerminalState, err error) {
	terminal = gamecore.TerminalNotStarted
	if p.Handle == nil || p.Base == nil || use == nil {
		return terminal, errors.New("Python requires a live SDK provider and callback")
	}
	if ownerErr := session.Check(p); ownerErr != nil {
		return terminal, ownerErr
	}
	var application *C.char
	if catalog != nil {
		executable := catalog.ApplicationExecutable()
		if executable == "" || !filepath.IsAbs(executable) || strings.IndexByte(executable, 0) >= 0 || !utf8.ValidString(executable) {
			return terminal, errors.New("Python requires a valid application executable from the selected asset catalog")
		}
		info, e := os.Stat(executable)
		if e != nil {
			return terminal, fmt.Errorf("Python application executable: %w", e)
		}
		if !info.Mode().IsRegular() {
			return terminal, errors.New("Python application executable is not a regular file")
		}
		application = C.CString(executable)
		defer C.free(unsafe.Pointer(application))
	}
	if !used.CompareAndSwap(false, true) {

		terminal = gamecore.TerminalUnknown
		return terminal, errors.New("SDK Python can only be initialized once per process")
	}
	var fail C.x5_python_failure
	loader := inputEnums + "\n" + bootstrap + stdlibBootstrap() + "\n" + saveCodec + "\n" + eventPopups + "\n" + worldBuilder + "\n" + replayMaps + "\n" + mapSigns + "\n" + bonasusOptions + profilePaths
	code := C.CString(loader)
	defer C.free(unsafe.Pointer(code))
	terminal = gamecore.TerminalUnknown
	handle := C.x5_python_start_v1(p.Handle, p.Base, code, application, &fail)
	if handle == nil {
		return terminal, errors.New(C.GoString(&fail.message[0]))
	}
	r := &Runtime{handle: handle, thread: platform.ThreadID(), provider: p,
		loaderDigest: fmt.Sprintf("%x", sha256.Sum256([]byte(loader)))}
	defer func() {
		r.cityTransfers.reset()
		if C.x5_python_close_v1(handle, &fail) == 1 {
			terminal = gamecore.TerminalComplete
		} else {

			err = errors.Join(err, errors.New(C.GoString(&fail.message[0])))
		}
		r.handle = nil
		if r.profileToken != 0 {
			r.profileToken.Delete()
		}
		if r.viewService != 0 {
			r.viewService.Delete()
		}
		if r.mapManager != 0 {
			r.mapManager.Delete()
		}
		if r.tabService != 0 {
			r.tabs.Retire()
			r.tabService.Delete()
		}
		if r.translation != 0 {
			r.translation.Delete()
		}
		if r.resolver != 0 {
			r.resolver.Delete()
		}
	}()
	r.profileHost = &profileHost{runtime: r, alarm: presentation.NewAlarm()}
	r.profileToken = cgo.NewHandle(r.profileHost)
	empty := C.CString("{}")
	bound := C.x5_python_profile_v1(r.handle, empty, C.uintptr_t(r.profileToken), &fail)
	C.free(unsafe.Pointer(empty))
	if bound == 0 {
		return terminal, errors.New(C.GoString(&fail.message[0]))
	}
	r.viewService = cgo.NewHandle(r)
	if C.x5_python_view_bind_v1(r.handle, C.uintptr_t(r.viewService), &fail) == 0 {
		return terminal, errors.New(C.GoString(&fail.message[0]))
	}
	if err := r.installTranslator(); err != nil {
		return terminal, err
	}
	r.debugLog, r.errorLog = os.Stderr, os.Stderr
	r.mapManager = cgo.NewHandle(r)
	if C.x5_python_map_bind_v1(r.handle, C.uintptr_t(r.mapManager), &fail) == 0 {
		return terminal, errors.New(C.GoString(&fail.message[0]))
	}
	return terminal, session.WithPython(p, r.invokeSDK, r.ModuleExists, r.rawWideArgs, func() error { return use(r) })
}

func (r *Runtime) ready() error {
	if r == nil || platform.ThreadID() != r.thread || r.handle == nil {
		return errors.New("Python runtime is retired or called off its owner thread")
	}
	return nil
}

func (r *Runtime) ReadInt(module, member string) (int64, error) {
	return r.integer(module, member, nil, false)
}

func (r *Runtime) CallTupleInt(module, function string, values ...int64) (int64, error) {
	return r.integer(module, function, values, true)
}

func (r *Runtime) integer(module, member string, values []int64, call bool) (int64, error) {
	var value C.int64_t
	e := r.invokeMember(module, member, values, call, &value)
	return int64(value), e
}

func (r *Runtime) invokeMember(module, member string, values []int64, call bool, value *C.int64_t) error {
	if err := r.ready(); err != nil {
		return err
	}
	if strings.ContainsRune(module, 0) || strings.ContainsRune(member, 0) || module == "" || member == "" {
		return errors.New("invalid Python module or member")
	}
	name, attr := C.CString(module), C.CString(member)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(attr))
	var fail C.x5_python_failure
	var invoke C.int
	if call {
		invoke = 1
	}
	return r.uiCall(func() error {
		return r.finishCall(C.x5_python_member_v1(r.handle, name, attr, (*C.int64_t)(unsafe.Pointer(unsafe.SliceData(values))), C.size_t(len(values)), invoke, value, &fail), &fail)
	})
}

func (r *Runtime) finishCall(ok C.int, f *C.x5_python_failure) error {
	text := C.GoString(&f.message[0])
	if ok == 0 {
		return errors.New(text)
	}
	if f.script == 0 {
		return nil
	}
	if !r.continueScripts {
		return errors.New(text)
	}
	return r.reportScriptError(text)
}

func (r *Runtime) reportScriptError(text string) error {
	if err := session.Check(r.provider); err != nil {
		return errors.Join(errors.New(text), err)
	}
	r.scriptErrors++
	if !r.scriptErrorPopups || r.tabs == nil || r.reportingError {
		return nil
	}

	r.reportingError = true
	defer func() { r.reportingError = false }()
	message := C.CString(text)
	defer C.free(unsafe.Pointer(message))
	var shown C.x5_python_failure
	return r.finishCall(C.x5_python_error_popup_v1(r.handle, message, &shown), &shown)
}

func (r *Runtime) ContinueAfterScriptErrors() { r.continueScripts = true }

func (r *Runtime) ScriptErrors() int { return r.scriptErrors }
