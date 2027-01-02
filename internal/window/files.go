//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "files.h"
#include "scene.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type FilePrompt struct {
	Mode         gfc.FileChooserMode `json:",omitempty"`
	Styles       *theme.Registry     `json:"-"`
	Extension    string
	Directory    string
	Folders      gfc.FolderRoot       `json:"-"`
	Shortcuts    []gfc.FileShortcut   `json:"-"`
	InitialName  string               `json:",omitempty"`
	ConfirmPath  string               `json:"-"`
	MessageTitle string               `json:",omitempty"`
	Text         *gfc.FileChooserText `json:",omitempty"`
	Save         bool
	Message      string `json:",omitempty"`
}
type FileDialog struct{ modal *fileModal }

func (w *Window) OpenFileDialog(p FilePrompt, receive func(string)) (*FileDialog, error) {
	if err := w.check(); err != nil {
		return nil, err
	}
	if receive == nil {
		return nil, errors.New("file dialog has no owner")
	}
	if p.Text == nil || p.Styles == nil {
		return nil, errors.New("file dialog requires application text and an active theme")
	}
	var root unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_scene_parent(w.native, &root, &fail) == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	m, err := w.makeFileModal(nodeRef(root), p, receive)
	if err != nil {
		return nil, err
	}
	return &FileDialog{modal: m}, nil
}

type FileChooserControls struct {
	Title, InitialName, Directory, FirstName string
	CurrentName, SelectedName                string
	FirstFile, Name, Path, Confirm           [4]float32
	MessagePanel, Cancel                     [4]float32
	TreeID                                   int `json:",omitempty"`
	FirstItemID                              int `json:",omitempty"`
}

func (d *FileDialog) VisibleControls() (*FileChooserControls, error) {
	if d == nil || d.modal == nil || d.modal.complete {
		return nil, nil
	}
	m := d.modal
	s := scene{w: m.w}
	if m.prompt.Message != "" {
		v := &FileChooserControls{Title: m.prompt.MessageTitle, MessagePanel: s.observedRect(m.controls.formSurfaces[0].frame), Confirm: s.observedRect(m.controls.formControls[0].node)}
		if len(m.controls.formControls) > 1 {
			v.Cancel = s.observedRect(m.controls.formControls[1].node)
		}
		return v, s.err
	}
	if m.tables == nil {
		return nil, nil
	}
	v := &FileChooserControls{Title: m.prompt.Text.Title, InitialName: m.prompt.InitialName, Directory: m.list.Directory, Name: s.observedRect(m.name), Path: s.observedRect(m.path), Confirm: s.observedRect(m.confirm)}
	if s.err != nil {
		return nil, s.err
	}
	if v.Name[2] <= 0 || v.Name[3] <= 0 {
		return nil, nil
	}
	var err error
	v.CurrentName = m.selected
	v.SelectedName, err = m.tables.selectedFile()
	if err != nil {
		return nil, err
	}
	if len(m.list.Files) > 0 {
		v.FirstName = m.list.Files[0].Name
		r, err := m.tables.FirstFileBounds()
		if err != nil {
			return nil, err
		}
		if r[2] <= 0 || r[3] <= 0 {
			return nil, nil
		}
		v.FirstFile = r
		if worldLoadTraceEnabled && len(m.tables.fileItems) > 0 {
			v.TreeID = s.integer(m.tables.files, "get_instance_id")
			v.FirstItemID = s.integer(m.tables.fileItems[0], "get_instance_id")
			if s.err != nil {
				observeWorldLoad("Window", "file-map-observation-error", map[string]any{"Error": s.err.Error()})
			}
		}
	}
	return v, nil
}

func (d *FileDialog) Poll() error {
	if d == nil || d.modal == nil {
		return nil
	}
	return d.modal.Poll()
}

func (d *FileDialog) Close() error {
	if d != nil && d.modal != nil {
		err := d.modal.Close()
		if err == nil {
			d.modal = nil
		}
		return err
	}
	return nil
}

//export x5_go_file_signal
func x5_go_file_signal(token C.uintptr_t, data *C.char, n C.size_t) {
	receive := cgo.Handle(token).Value().(func(string))
	receive(string(unsafe.Slice((*byte)(unsafe.Pointer(data)), int(n))))
}

func (s *scene) listenText(node nodeRef, name string, path bool, receiver cgo.Handle) {
	var fail C.x5_win_error
	if !s.checkNativeGuard() {
		return
	}
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	var has C.int
	if path {
		has = 1
	}
	var ok C.int
	callErr := s.w.withNativeCall(func() {
		ok = C.x5_file_connect(s.w.native, unsafe.Pointer(node), n, C.uintptr_t(receiver), has, &fail)
	})
	if ok == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
	s.err = errors.Join(s.err, callErr)
	s.checkNativeGuard()
}
