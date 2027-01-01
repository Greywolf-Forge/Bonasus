//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "map_python.h"
#include "terrain.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"path"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
)

type CallbackKind int

const (
	ScalarCall CallbackKind = iota
	VectorCall
	VoidCall
	WideCall
	RawWideCall
	NarrowCall
	ByteCall
	FloatCall
)

type PythonResult struct {
	Called, Written, Default, Raised bool
	Value                            int32
	Values                           []int32
}
type PythonCall func(module, method string, args unsafe.Pointer, kind CallbackKind) (PythonResult, error)

type PythonWideArgs func([]uint16) (unsafe.Pointer, func(), error)
type ModuleLookup func(name string, load bool) (bool, error)
type pythonHost struct {
	mapModule    string
	eventCalls   uint64
	call         PythonCall
	moduleExists ModuleLookup
	wideArgs     PythonWideArgs
	lastDefault  bool
}
type selectedMap struct {
	mapGenerationCalls                                                                     uint64
	mapGenerationLost                                                                      bool
	elementsReady, diplomacyReady, startsReady, finalized, turnPrepared, gameStartReported bool
	awaitingStartEvent                                                                     bool
	grid                                                                                   Layout
	terrainReady, elementsStarted                                                          bool
	name                                                                                   string
	plotsPerCellX, plotsPerCellY                                                           int32
	plotKinds, terrainKinds                                                                int32
}

func MapGenerationCalls(p gamecore.Provider) (uint64, bool) {
	h, err := postMenuOwner(p)
	if err != nil || h.mapScript == nil || h.mapScript.mapGenerationLost {
		return 0, false
	}
	return h.mapScript.mapGenerationCalls, true
}

type MapSettings struct {
	Module   string
	Source   assets.MapSource
	Hidden   int
	Defaults []int32
	Values   []int32 `json:",omitempty"`
}

func WithMap(p gamecore.Provider, name string, use func(MapSettings) error) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.catalog == nil || h.mapScript != nil || h.python == nil || use == nil {
		return errors.New("map requires an active catalog, interpreter and a single selection")
	}
	source, found, err := h.catalog.LookupMap(name)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("map source %q unavailable", name)
	}
	filename := path.Base(source.Path)
	stem := strings.TrimSuffix(filename, path.Ext(filename))
	h.mapScript = &selectedMap{name: stem}
	defer func() { h.mapScript = nil }()
	v := sdkUnits([]rune(stem))
	var out C.x5_map_settings
	var f C.x5_failure
	ok := C.x5_select_map_v1(p.Handle, p.Base, (*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(v))), C.size_t(len(v)), &out, &f)
	defer C.free(unsafe.Pointer(out.values))
	if ok == 0 {
		return errors.Join(errors.New(C.GoString(&f.text[0])), h.err)
	}
	if h.err != nil {
		return h.err
	}
	result := MapSettings{Module: stem, Source: source, Hidden: int(out.hidden), Defaults: make([]int32, int(out.count))}
	copy(result.Defaults, unsafe.Slice((*int32)(unsafe.Pointer(out.values)), len(result.Defaults)))
	return use(result)
}

func WithPython(p gamecore.Provider, call PythonCall, lookup ModuleLookup, wideArgs PythonWideArgs, use func() error) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.python != nil || call == nil || lookup == nil || wideArgs == nil || use == nil {
		return errors.New("invalid Python owner")
	}
	h.python = &pythonHost{call: call, moduleExists: lookup, wideArgs: wideArgs}
	defer func() {
		h.releaseScriptForms()
		h.beginWorldScreens = nil
		h.endWorldScreens = nil
		h.updateScreens = nil
		h.builderUI = nil
		h.screenMouse = nil
		h.mainMinimapReceiver = nil
		h.mainCameraMinimapBorrow = nil
		h.mainCameraMinimapFirstCopy = nil
		h.changedMinimaps = nil
		h.nonpassingScreens = nil
		h.spaceShipScreenUp = nil
		h.python = nil
	}()
	return use()
}

func mapOwner(token C.uintptr_t) *services {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed {
		return nil
	}
	return h
}

//export x5_map_live
func x5_map_live(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h != nil && h.python != nil {
		return 1
	}
	return 0
}

//export x5_python_refused
func x5_python_refused(token C.uintptr_t, reason *C.char) {
	if h := mapOwner(token); h != nil {
		h.fail(fmt.Errorf("SDK Python: %s", C.GoString(reason)))
	}
}

//export x5_map_description
func x5_map_description(filename *C.char) C.int {
	if assets.IsWorldBuilder(C.GoString(filename)) {
		return 1
	}
	return 0
}

//export x5_selected_map
func x5_selected_map(token C.uintptr_t, data *C.x5_wide, n C.size_t) *C.char {
	h := mapOwner(token)
	if h == nil || h.python == nil {
		return nil
	}
	current, err := wideText(data, n)
	if err != nil {
		h.fail(err)
		return nil
	}
	name, found := h.python.resolveMapName(current)
	if !found {
		return nil
	}
	narrow, err := h.codePage.Encode(name)
	if err != nil {
		h.fail(err)
		return nil
	}
	return C.CString(narrow)
}

func (host *pythonHost) resolveMapName(current string) (string, bool) {
	if current != "" {
		host.mapModule = current
	}
	if assets.IsWorldBuilder(host.mapModule) {
		return "", false
	}
	if host.mapModule == "" {
		return "CvMapScriptInterface", true
	}
	return host.mapModule, true
}

//export x5_map_exists
func x5_map_exists(token C.uintptr_t, name *C.char) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if h.catalog == nil {
		h.fail(errors.New("map query outside a selected catalog"))
		return 0
	}
	_, found, err := h.catalog.LookupMap(C.GoString(name))
	if err != nil {
		h.fail(err)
		return 0
	}
	if found {
		return 1
	}
	return 0
}

//export x5_module_exists
func x5_module_exists(token C.uintptr_t, name *C.char, load C.int) C.int {
	h := mapOwner(token)
	if h == nil || h.python == nil || name == nil {
		return 0
	}
	found, err := h.python.moduleExists(C.GoString(name), load != 0)
	if err != nil {
		h.fail(err)
		return 0
	}
	if found {
		return 1
	}
	return 0
}

func (h *services) pythonModule(raw string) string {
	name, err := h.codePage.Decode([]byte(raw))
	if err != nil {
		h.fail(err)
		return ""
	}
	if m := h.mapScript; m != nil && (strings.EqualFold(name, m.name+".py") || strings.EqualFold(name, m.name)) {
		return m.name
	}
	return name
}

//export x5_map_scalar
func x5_map_scalar(token C.uintptr_t, mod, method *C.char, args unsafe.Pointer, out *C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil || h.python == nil {
		return 0
	}
	name, fn := h.pythonModule(C.GoString(mod)), C.GoString(method)
	r, err := h.python.call(name, fn, args, ScalarCall)
	h.python.lastDefault = r.Default
	if err != nil {
		h.fail(err)
		return 0
	}
	if !r.Called {
		return 0
	}
	if strings.EqualFold(name, "CvEventInterface") && fn == "onEvent" {
		h.python.eventCalls++
	}
	if r.Written {
		if (fn == "getNumCustomMapOptions" || fn == "getNumHiddenCustomMapOptions") && r.Value < 0 {
			h.fail(fmt.Errorf("%s returned negative count %d", fn, r.Value))
			return 0
		}
		*out = C.int32_t(r.Value)
	}
	return 1
}

//export x5_map_default
func x5_map_default(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h != nil && h.python != nil && h.python.lastDefault {
		return 1
	}
	return 0
}

func (h *services) mapGenerationBounds() (C.x5_generation, error) {
	var out C.x5_generation
	live := activeClient.Load()
	if live == nil || live.host != h {
		return out, errors.New("map bounds lost their active SDK callback owner")
	}
	var failure C.x5_failure
	if C.x5_generation_bounds_v1(live.provider.Handle, live.provider.Base, &out, &failure) == 0 {
		return out, errors.New(C.GoString(&failure.text[0]))
	}
	return out, nil
}

//export x5_map_other
func x5_map_other(token C.uintptr_t, mod, method *C.char, args unsafe.Pointer, resultKind C.int, output **C.int32_t, count *C.size_t) C.int {
	h := mapOwner(token)
	if h == nil || h.python == nil {
		return 0
	}
	m := h.mapScript
	name, fn := h.pythonModule(C.GoString(mod)), C.GoString(method)
	kind := VoidCall
	switch resultKind {
	case C.X5_RESULT_VECTOR:
		kind = VectorCall
	case C.X5_RESULT_WIDE:
		kind = WideCall
	case C.X5_RESULT_NARROW:
		kind = NarrowCall
	case C.X5_RESULT_BYTES:
		kind = ByteCall
	case C.X5_RESULT_FLOATS:
		kind = FloatCall
	case C.X5_RESULT_VOID:
	default:
		h.fail(errors.New("invalid SDK Python callback kind"))
		return 0
	}
	var bounds C.x5_generation
	if kind == VectorCall && fn == "generatePlotTypes" {

		var err error
		bounds, err = h.mapGenerationBounds()
		if err != nil {
			h.fail(err)
			return 0
		}
	}

	if kind == VoidCall && m != nil && name == m.name && fn == "beforeGeneration" {
		if m.mapGenerationCalls == ^uint64(0) {
			m.mapGenerationLost = true
		} else {
			m.mapGenerationCalls++
		}
	}
	r, err := h.python.call(name, fn, args, kind)
	h.python.lastDefault = r.Default
	if err != nil {
		h.fail(err)
		return 0
	}
	if !r.Called {
		return 0
	}
	if kind == WideCall || kind == NarrowCall || kind == ByteCall || kind == FloatCall {
		if !r.Written {
			return C.X5_PY_KEEP_RESULT
		}
		writePythonValues(r.Values, output, count)
		return C.X5_PY_WRITE_RESULT
	}
	if kind == VoidCall || r.Default {
		return 1
	}
	switch fn {
	case "getGridSize":
		if len(r.Values) == 2 {
			if _, _, err = mapDimensions(r.Values[0], r.Values[1], m.plotsPerCellX, m.plotsPerCellY); err != nil {
				h.fail(err)
				return 0
			}
		}
	case "generatePlotTypes", "generateTerrainTypes":
		if fn == "generateTerrainTypes" {

			bounds, err = h.mapGenerationBounds()
			if err != nil {
				h.fail(err)
				return 0
			}
		}
		limit := int32(bounds.plot_kinds)
		if fn == "generateTerrainTypes" {
			limit = int32(bounds.terrain_kinds)
		}
		plots := int32(bounds.plots)
		if plots <= 0 || len(r.Values) != int(plots) {
			h.fail(fmt.Errorf("%s returned %d values for %d SDK plots", fn, len(r.Values), plots))
			return 0
		}
		for index, id := range r.Values {
			if id < 0 || id >= limit {
				h.fail(fmt.Errorf("%s returned ID %d for plot %d, active catalog has %d entries", fn, id, index, limit))
				return 0
			}
		}
	case "WorldBuilderGetHighlightPlot":

		if len(r.Values) == 1 {
			h.fail(errors.New("WorldBuilderGetHighlightPlot returned one coordinate"))
			return 0
		}
	}
	if !r.Written {
		return C.X5_PY_KEEP_RESULT
	}
	writePythonValues(r.Values, output, count)
	return C.X5_PY_WRITE_RESULT
}

func writePythonValues(values []int32, output **C.int32_t, count *C.size_t) {
	if len(values) > 0 {
		*output = (*C.int32_t)(C.CBytes(unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(values))), len(values)*4)))
	}
	*count = C.size_t(len(values))
}
