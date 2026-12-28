//go:build bts319 && linux && amd64 && cgo

package script

import (
	"fmt"

	"bonasusx5/internal/session"
)

type MapOption struct {
	Name        string
	Values      []string
	Default     int32
	Random      bool
	LabelFailed bool
}

func (r *Runtime) menuMapOptions(module string) ([]MapOption, int, error) {

	hidden, e := r.indexedMapCall(module, "getNumHiddenCustomMapOptions", session.ScalarCall)
	if e != nil {
		return nil, 0, e
	}
	count, e := r.indexedMapCall(module, "getNumCustomMapOptions", session.ScalarCall)
	if e != nil {
		return nil, 0, e
	}
	if count.Value < 0 || hidden.Value < 0 || hidden.Value > count.Value {
		return nil, 0, fmt.Errorf("%s reports %d hidden out of %d options", module, hidden.Value, count.Value)
	}
	options, e := r.describeMapOptions(module, count.Value, func(i int32) (int32, error) {
		def, err := r.indexedMapCall(module, "getCustomMapOptionDefault", session.ScalarCall, i)
		if err != nil || !def.Called {
			return -1, err
		}
		return def.Value, nil
	})
	return options, int(hidden.Value), e
}

func (r *Runtime) describeMapOptions(module string, count int32, defaultAt func(int32) (int32, error)) ([]MapOption, error) {
	text := func(opt *MapOption, key string, indexes ...int32) (string, error) {
		res, e := r.indexedMapCall(module, key, session.WideCall, indexes...)
		if e != nil {
			return "", e
		}

		if res.Raised {
			opt.LabelFailed = true
			return "", nil
		}
		if !res.Written {
			return "", fmt.Errorf("%s.%s%v returned no text", module, key, indexes)
		}
		return string(res.Values), nil
	}
	var options []MapOption
	for i := int32(0); i < count; i++ {
		var opt MapOption
		var e error
		if opt.Name, e = text(&opt, "getCustomMapOptionName", i); e != nil {
			return nil, e
		}
		n, e := r.indexedMapCall(module, "getNumCustomMapOptionValues", session.ScalarCall, i)
		if e != nil {
			return nil, e
		}
		if n.Value <= 0 {
			return nil, fmt.Errorf("%s option %d has no values", module, i)
		}
		for j := int32(0); j < n.Value; j++ {
			name, e := text(&opt, "getCustomMapOptionDescAt", i, j)
			if e != nil {
				return nil, e
			}
			opt.Values = append(opt.Values, name)
		}
		opt.Default, e = defaultAt(i)
		if e != nil {
			return nil, e
		}
		if opt.Default < -1 || opt.Default >= n.Value {
			return nil, fmt.Errorf("%s option %d default %d, %d values", module, i, opt.Default, n.Value)
		}
		random, e := r.indexedMapCall(module, "isRandomCustomMapOption", session.ScalarCall, i)
		if e != nil {
			return nil, e
		}
		opt.Random = !random.Called || random.Value != 0
		options = append(options, opt)
	}
	return options, nil
}

func (r *Runtime) PrepareMapOptions(m *session.MapSettings, selected []int32) error {
	return session.PrepareMapOptions(r.provider, m, selected, func(index int, method string) (session.PythonResult, error) {
		return r.indexedMapCall(m.Module, method, session.ScalarCall, int32(index))
	})
}
