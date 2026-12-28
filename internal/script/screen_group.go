//go:build bts319 && linux && amd64 && cgo

package script

func (r *Runtime) CloseScreenGroup(group int32) error {
	if e := r.ready(); e != nil {
		return e
	}
	if r.tabs == nil {
		return nil
	}
	return r.uiCall(func() error { return r.tabs.CloseScreenGroup(group, r.hideScreen) })
}
