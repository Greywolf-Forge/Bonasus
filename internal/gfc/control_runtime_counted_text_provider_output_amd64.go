// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeCountedTextProviderOutput struct {
	provider *controlRuntimeCountedTextProviderBirth
	dst      *controlRuntimeCountedWideCell
	start    uint32
	count    int32

	substring *controlRuntimeCountedWideSubstring
	entered   bool
	value     bool
	result    error
}

func (f *controlRuntimeCountedTextProviderOutput) Run() (bool, error) {
	if f == nil {
		return false, errControlCountedWide
	}
	if f.entered {
		return f.value, f.result
	}
	f.entered = true
	f.result = errors.New("counted text provider output has not returned")
	if f.provider == nil {
		f.result = errControlCountedWide
		return false, f.result
	}

	f.substring = &controlRuntimeCountedWideSubstring{
		pool: f.provider.pool, src: &f.provider.value, dst: f.dst,
		start: f.start, count: f.count,
	}
	if _, err := f.substring.Run(); err != nil {
		f.result = err
		return false, err
	}

	f.value, f.result = true, nil
	return f.value, f.result
}
