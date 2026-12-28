//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"
import (
	"errors"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/session"
)

func (r *Runtime) BindText(catalog *gametext.Catalog) error {
	if err := r.ready(); err != nil {
		return err
	}
	if catalog == nil || catalog.Entries() == 0 || r.textCatalog != nil {
		return errors.New("Python needs one completed game text catalog")
	}
	if err := r.installTranslator(); err != nil {
		return err
	}
	r.textCatalog = catalog
	return nil
}

func (r *Runtime) installTranslator() error {
	if r.translation != 0 {
		return nil
	}
	token := cgo.NewHandle(r)
	var f C.x5_python_failure
	if C.x5_python_text_bind_v1(r.handle, C.uintptr_t(token), &f) == 0 {
		token.Delete()
		return errors.New(C.GoString(&f.message[0]))
	}
	r.translation = token
	return nil
}

func (r *Runtime) GetText(module, instance, key string, args ...gametext.Argument) (string, error) {
	if err := r.ready(); err != nil {
		return "", err
	}
	if strings.ContainsRune(module, 0) || strings.ContainsRune(instance, 0) || strings.ContainsRune(key, 0) {
		return "", errors.New("NUL in Python text request")
	}
	m, obj, k := C.CString(module), C.CString(instance), C.CString(key)
	defer C.free(unsafe.Pointer(m))
	defer C.free(unsafe.Pointer(obj))
	defer C.free(unsafe.Pointer(k))
	values := make([]C.x5_pytext_arg, len(args))
	for i, arg := range args {
		if arg.IsText {
			if strings.IndexByte(arg.Text, 0) >= 0 {
				return "", errors.New("NUL in Python text argument")
			}
			data := C.CString(arg.Text)
			defer C.free(unsafe.Pointer(data))
			values[i].kind = C.X5_TX_STR
			values[i].text = data
			values[i].size = C.size_t(len(arg.Text))
		} else if arg.IsFloat {
			values[i].kind = C.X5_TX_FLOAT
			values[i].real = C.float(arg.Real)
		} else {
			values[i].kind = C.X5_TX_INT
			values[i].number = C.int32_t(arg.Number)
		}
	}
	var fail C.x5_python_failure
	var result *C.char
	defer func() { C.free(unsafe.Pointer(result)) }()
	if err := r.uiCall(func() error {
		if C.x5_python_text_read_v1(r.handle, m, obj, k, unsafe.SliceData(values), C.size_t(len(values)), &result, &fail) == 0 {
			return errors.New(C.GoString(&fail.message[0]))
		}
		return nil
	}); err != nil {
		return "", err
	}
	return C.GoString(result), nil
}

//export x5_go_python_text
func x5_go_python_text(token C.uintptr_t, key *C.char, values *C.x5_pytext_arg, size C.size_t, symbol C.int, result **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	var text string
	var err error
	args := make([]gametext.Argument, int(size))
	for i, v := range unsafe.Slice(values, len(args)) {
		switch v.kind {
		case C.X5_TX_STR:
			args[i] = gametext.Argument{IsText: true, Text: string(unsafe.Slice((*byte)(unsafe.Pointer(v.text)), int(v.size)))}
		case C.X5_TX_FLOAT:
			args[i] = gametext.Argument{IsFloat: true, Real: float32(v.real)}
		case C.X5_TX_INT:
			args[i].Number = int32(v.number)
		default:
			*result = C.CString("unrecognized Python argument descriptor")
			return 0
		}
	}
	if symbol != 0 {
		if r.textCatalog != nil {
			text, err = r.textCatalog.Symbol(C.GoString(key))
		} else {
			text, err = session.ApplicationSymbol(r.provider, C.GoString(key))
		}
	} else if r.diplomacy != nil && r.textCatalog != nil {
		text, err = r.textCatalog.PythonActorText(C.GoString(key), args, r.diplomacyWord)
	} else if r.textCatalog != nil {
		text, err = r.textCatalog.PythonText(C.GoString(key), args)
	} else {
		text, err = session.ApplicationText(r.provider, C.GoString(key), args...)
	}
	if err != nil {
		*result = C.CString(err.Error())
		return 0
	}
	*result = C.CString(text)
	return 1
}

//export x5_go_python_object_text
func x5_go_python_object_text(token C.uintptr_t, key *C.char, raw C.int, form C.int32_t, result **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	text, err := session.ApplicationObjectText(r.provider, C.GoString(key), raw != 0, int32(form))
	if err != nil {
		*result = C.CString(err.Error())
		return 0
	}
	*result = C.CString(text)
	return 1
}
