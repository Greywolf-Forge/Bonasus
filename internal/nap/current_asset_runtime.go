// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"reflect"
)

type CurrentAssetRuntime struct {
	Source      CurrentRuntimeFactory
	NativeClone NativeCloneRuntime

	Bind func(*CurrentImport) error
}

type CurrentAssetRuntimeResolver func(CurrentSourceView, AssetRef) (CurrentAssetRuntime, error)

func checkedCurrentAssetRuntime(ops CurrentAssetRuntime) (CurrentAssetRuntime, error) {
	if ops.Source == nil {
		if ops.NativeClone != nil || ops.Bind != nil {
			return CurrentAssetRuntime{}, errors.New("CURRENT asset runtime operations lack their SOURCE factory")
		}
		return ops, nil
	}
	source := ops.Source
	ops.Source = func(world CurrentWorld) (CurrentRuntime, error) {
		runtime, err := source(world)
		return requiredCurrentAssetRuntime(runtime, err, "SOURCE")
	}
	if clone := ops.NativeClone; clone != nil {
		ops.NativeClone = func(old CurrentRuntime, world CurrentWorld) (CurrentRuntime, error) {
			runtime, err := clone(old, world)
			return requiredCurrentAssetRuntime(runtime, err, "native copy")
		}
	}
	return ops, nil
}

func requiredCurrentAssetRuntime(runtime CurrentRuntime, err error, stage string) (CurrentRuntime, error) {
	if err != nil {

		return nil, err
	}
	missing := runtime == nil
	if !missing {
		value := reflect.ValueOf(runtime)
		switch value.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
			missing = value.IsNil()
		}
	}
	if missing {
		return nil, fmt.Errorf("CURRENT asset %s factory returned no typed runtime", stage)
	}
	return runtime, err
}

func (ops CurrentAssetRuntime) bind(origin *CurrentImport) error {
	if ops.Bind == nil {
		return nil
	}
	return ops.Bind(origin)
}
