//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdint.h>
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func BeginInterfaceLoading(p gamecore.Provider) (finish func(), err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if h.loadingInterface {
		return nil, errors.New("interface loading is already active")
	}
	h.loadingInterface = true
	finished := false
	return func() {
		if !finished {
			h.loadingInterface = false
			finished = true
		}
	}, nil
}

//export x5_host_game_initializing
func x5_host_game_initializing(token C.uintptr_t) C.int {
	h := mapOwner(token)
	return truth(h != nil && h.loadingInterface)
}

func InterfaceRetiring(p gamecore.Provider) (bool, error) {
	if e := Check(p); e != nil {
		return false, e
	}
	return activeClient.Load().host.returnMenu != nil, nil
}

func ApplicationDone(p gamecore.Provider) (bool, error) {
	if e := Check(p); e != nil {
		return false, e
	}
	return activeClient.Load().host.done, nil
}

//export x5_host_set_done
func x5_host_set_done(token C.uintptr_t, value C.int) {
	if h := entityHost(token); h != nil {
		h.done = value != 0
	}
}

//export x5_host_return_menu
func x5_host_return_menu(token C.uintptr_t, set C.int, file *C.char) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	if set != 0 {
		name, e := h.codePage.Decode([]byte(C.GoString(file)))
		if e != nil {
			h.fail(e)
			return 0
		}
		h.returnMenu = &name
	}
	return truth(h.returnMenu != nil)
}

type MainMenuRequest struct{ LoadFile string }

func (m *MainMenuRequest) Error() string { return "SDK requested return to the main menu" }

func CheckInterfaceRetirement(p gamecore.Provider) error {
	if e := Check(p); e != nil {
		return e
	}
	h := activeClient.Load().host
	if h.returnMenu != nil {
		return &MainMenuRequest{LoadFile: *h.returnMenu}
	}
	return nil
}
