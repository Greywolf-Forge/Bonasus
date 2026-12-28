//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "basic.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"fmt"
	"unsafe"
)

type PreMenuResult struct {
	Defines                map[string]DefineReference
	Terrains, Technologies []BasicInfo
	Playable, AIPlayable   int
}

func (host *services) closePreMenu(p gamecore.Provider) error {
	if !host.preMenu {
		return nil
	}
	host.preMenu = false
	var diag C.x5_failure
	if C.x5_finish_pre_menu_v1(p.Handle, p.Base, &diag) == 0 {
		return errors.New(C.GoString(&diag.text[0]))
	}
	return nil
}

func readPreMenuGlobals(p gamecore.Provider, host *services) (r PreMenuResult, err error) {
	if err = host.checkActionInputs(p, true); err != nil {
		return r, err
	}
	end, err := host.beginInfoRecords()
	if err != nil {
		return r, err
	}
	defer end()
	var data C.x5_pre_menu
	var diag C.x5_failure
	host.preMenu = true
	ok := C.x5_load_pre_menu_v1(p.Handle, p.Base, &data, &diag)
	if ok != 0 {
		defer C.x5_free_info_rows_v1(&data.terrains)
		defer C.x5_free_info_rows_v1(&data.technologies)
	}
	if host.err != nil {
		return r, host.err
	}
	if ok == 0 {
		return r, errors.New(C.GoString(&diag.text[0]))
	}
	if len(host.open) != 0 {
		return r, fmt.Errorf("SDK retained %d pre-menu XML cursors", len(host.open))
	}
	r.Playable, r.AIPlayable = int(data.playable), int(data.ai_playable)
	for _, field := range []struct {
		src  C.x5_info_types
		dest *[]BasicInfo
	}{
		{data.terrains, &r.Terrains}, {data.technologies, &r.Technologies},
	} {
		values := make([]BasicInfo, int(field.src.count))
		for i, row := range unsafe.Slice(field.src.items, len(values)) {
			values[i], err = host.copyInfo(row)
			if err != nil {
				return r, err
			}
		}
		*field.dest = values
	}
	return r, nil
}

type BuildFeature struct {
	Tech             string
	Time, Production int
	Remove           bool
}

func InspectBuildFeature(p gamecore.Provider, build, feature string) (v BuildFeature, err error) {
	if e := Check(p); e != nil {
		return v, e
	}
	if !activeClient.Load().host.preMenu {
		return v, errors.New("build query requires loaded pre-menu Infos")
	}
	b, f := C.CString(build), C.CString(feature)
	defer C.free(unsafe.Pointer(b))
	defer C.free(unsafe.Pointer(f))
	var tech *C.char
	var values [3]C.int32_t
	var diag C.x5_failure
	if C.x5_build_feature_v1(p.Handle, p.Base, b, f, &tech, &values[0], &diag) == 0 {
		return v, errors.New(C.GoString(&diag.text[0]))
	}
	return BuildFeature{C.GoString(tech), int(values[0]), int(values[1]), values[2] != 0}, nil
}
