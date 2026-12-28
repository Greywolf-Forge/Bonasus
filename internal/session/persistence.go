//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "persistence.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"bonasusx5/internal/gamecore"
)

type FileOperation int

const (
	QuickSave  FileOperation = C.X5_FILE_QUICK_SAVE
	ChooseSave FileOperation = C.X5_FILE_SAVE
	QuickLoad  FileOperation = C.X5_FILE_QUICK_LOAD
	ChooseLoad FileOperation = C.X5_FILE_LOAD
)

const (
	normalSaveSlot = 3
	GroupSaveSlot  = 4
)

type FileRequest struct {
	Operation FileOperation
	Slot      int
}

//export x5_request_file
func x5_request_file(token C.uintptr_t, op, slot C.int) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	if !h.mappedClient || h.shuttingDown {
		h.fail(errors.New("file control requires the live application"))
		return
	}
	if FileOperation(op) == ChooseSave && slot != normalSaveSlot && slot != GroupSaveSlot {
		h.fail(fmt.Errorf("unsupported SDK save type %d", slot))
		return
	}
	h.fileRequests = append(h.fileRequests, FileRequest{FileOperation(op), int(slot)})
}
func TakeFileRequests(p gamecore.Provider) ([]FileRequest, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	requests := h.fileRequests
	h.fileRequests = nil
	return requests, nil
}
func QuickSaveName(p gamecore.Provider) (string, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return "", e
	}
	var raw *C.char
	var fail C.x5_failure
	if C.x5_quick_name(p.Handle, p.Base, (**C.char)(&raw), &fail) == 0 {
		return "", errors.New(C.GoString(&fail.text[0]))
	}
	return h.codePage.Decode([]byte(C.GoString(raw)))
}

type groupSaveMessage struct {
	sender int
	name   string
	write  func(string) error
}

func SubmitGroupSave(p gamecore.Provider, name string, write func(string) error) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if write == nil || name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "\\:\x00\r\n") {
		return errors.New("invalid group save receiver or filename")
	}
	seat, count, e := dealSeat(p)
	if e != nil {
		return e
	}
	if seat < 0 || seat >= count {
		return errors.New("group save requires an active player")
	}
	h.transport.enqueue(localMessage{app: groupSaveMessage{int(seat), name, write}})
	return h.finishInput(p)
}

func (m groupSaveMessage) execute(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	sender, e := playerTurnIdentity(p, m.sender)
	if e != nil {
		return e
	}
	active, count, e := dealSeat(p)
	if e != nil {
		return e
	}
	if active < 0 || active >= count {
		return errors.New("group save lost its active player")
	}
	var duration C.int32_t
	var failure C.x5_failure
	if C.x5_message_time_v1(p.Handle, p.Base, &duration, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	const displayOnly = 1
	if err := h.publishHUD(HUDMessage{Player: int(active), Turn: sender.Turn, Length: int(duration), Force: true, Type: displayOnly, Color: -1, X: -1, Y: -1,
		Text: sender.Name + " initiated a Save.  Saving Game..."}); err != nil {
		return err
	}
	return m.write(m.name)
}
