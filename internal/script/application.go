//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"io"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/session"
)

func (r *Runtime) SetLogs(debug, diagnostic io.Writer) error {
	if err := r.ready(); err != nil {
		return err
	}
	if debug == nil || diagnostic == nil {
		return errors.New("missing Python log destination")
	}
	r.debugLog, r.errorLog = debug, diagnostic
	return nil
}

//export x5_python_log
func x5_python_log(token C.uintptr_t, diagnostic C.int, data *C.char, n C.size_t, out **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if e := r.ready(); e != nil {
		*out = C.CString(e.Error())
		return 0
	}
	w := r.debugLog
	if diagnostic != 0 {
		w = r.errorLog
	}
	buf := unsafe.Slice((*byte)(unsafe.Pointer(data)), int(n))
	wrote, e := w.Write(buf)
	if e == nil && wrote != len(buf) {
		e = io.ErrShortWrite
	}
	if e != nil {
		*out = C.CString(e.Error())
		return 0
	}
	return 1
}

func WithApplication(path string, catalog *assets.Catalog, profile session.Profile, configure func(*Runtime) error, use func(*Runtime, gamecore.Provider, *gametext.Catalog) error) (session.BootstrapResult, error) {
	var active *Runtime
	start := func(p gamecore.Provider, resume func() error) error {
		run := func(r *Runtime) (err error) {
			if err = session.BindApplicationRuntime(p); err != nil {
				return err
			}
			active = r
			defer func() { active = nil }()
			if err = r.BindAssets(catalog); err != nil {
				return err
			}
			var f C.x5_python_failure
			if C.x5_python_application_streams_v1(r.handle, 1, &f) == 0 {
				return errors.New(C.GoString(&f.message[0]))
			}
			defer func() {
				if C.x5_python_application_streams_v1(r.handle, 0, &f) == 0 {
					err = errors.Join(err, errors.New(C.GoString(&f.message[0])))
				}
			}()
			if configure != nil {
				if err = configure(r); err != nil {
					return err
				}
			}

			if saved := profile.StartupProfile; saved != nil {
				if err = session.BindPlayerOptions(p, saved.Player); err != nil {
					return err
				}
				if err = session.BindGraphicsOptions(p, saved.Graphics, saved.GraphicsLevel); err != nil {
					return err
				}
				r.profileHost.profile = saved
			}
			if err = session.ReportApplicationInit(p); err != nil {
				return err
			}
			defer func() {
				if session.Check(p) == nil {
					err = errors.Join(err, session.ReportApplicationExit(p))
				}
			}()
			result, e := r.invokeSDK("CvAppInterface", "init", nil, session.VoidCall)
			if e != nil {
				return e
			}
			if !result.Called {
				return errors.New("CvAppInterface.init is absent")
			}
			return resume()
		}
		return session.WithPythonRuntimeTerminal(p, func() (gamecore.TerminalState, error) {
			return withRuntime(p, catalog, run)
		})
	}
	return session.WithStartup(path, catalog, profile, start, func(p gamecore.Provider, text *gametext.Catalog) error {
		if e := active.BindText(text); e != nil {
			return e
		}
		if saved := profile.StartupProfile; saved != nil {
			if err := active.BindUserProfile(saved); err != nil {
				return err
			}
		}
		if profile.PreMenu || profile.PostMenu {
			if err := session.ReportApplicationActive(p); err != nil {
				return err
			}
		}
		if use != nil {
			return use(active, p, text)
		}
		return nil
	})
}
