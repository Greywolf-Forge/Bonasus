//go:build bts319 && linux && amd64 && cgo

package script

import "bonasusx5/internal/session"

func (r *Runtime) screenMouse(kind session.ScreenMouse, shift, ctrl, alt bool) (handled bool, err error) {
	err = r.uiCall(func() error {
		var e error
		handled, e = r.tabs.VisitPointerScreens(func(id int32) (bool, error) {
			name := "mouseOverPlot"
			typ := session.VoidCall
			args := []int32{id}
			switch kind {
			case session.ScreenLeftDown:
				name, typ = "leftMouseDown", session.ScalarCall
				for _, v := range []bool{shift, ctrl, alt} {
					var bit int32
					if v {
						bit = 1
					}
					args = append(args, bit)
				}
			case session.ScreenRightDown:
				name = "rightMouseDown"
			}
			v, e := r.indexedMapCall("CvScreensInterface", name, typ, args...)
			if e != nil {
				return false, e
			}
			if kind == session.ScreenOverPlot {
				return false, nil
			}

			return v.Called && (!v.Written || v.Value != 0), nil
		})
		return e
	})
	return
}
