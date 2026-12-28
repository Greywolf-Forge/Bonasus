//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/session"
	"errors"
	"fmt"
)

func (r *Runtime) ShowIntroMovie() error {
	if r.noIntroMovie {
		return nil
	}
	result, err := r.indexedMapCall("CvScreensInterface", "showIntroMovie", session.VoidCall, 0)
	if err == nil && !result.Called {
		return errors.New("installed CvScreensInterface has no showIntroMovie callback")
	}
	return err
}

func (r *Runtime) ShowHallOfFame() error {
	return r.invokeMember("CvScreensInterface", "showHallOfFame", []int64{1}, true, nil)
}

func (r *Runtime) ShowOptions() error {
	return r.showMenuScreen("showOptionsScreen")
}

func (r *Runtime) ShowCivilopedia() error {
	return r.showMenuScreen("pediaShow")
}

func (r *Runtime) showMenuScreen(method string) error {
	result, err := r.invokeSDK("CvScreensInterface", method, nil, session.VoidCall)
	if err == nil && !result.Called {
		return fmt.Errorf("installed CvScreensInterface has no %s callback", method)
	}
	return err
}
