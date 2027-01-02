//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "pointer.h"
#include "pull_down.h"
#include "scene.h"
#include "texture.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type fileModal struct {
	priorScroll                *DialogTree
	w                          *Window
	prompt                     FilePrompt
	list                       gfc.FileList
	styles                     theme.FileControlStyles
	fields                     gfc.ChooserFieldMetrics
	root, shield               nodeRef
	extentHandle               cgo.Handle
	controls                   *DialogTree
	tables                     *fileTables
	bounds                     gfc.ChooserTables
	path, name, confirm        nodeRef
	selected                   string
	receive                    func(string)
	complete, dirty, maximized bool
	failure                    error
	notice                     *FileDialog
	noticeDone                 bool
	action                     func()
	readinessTrace             fileReadinessTrace
	readinessTraceSeen         bool
}

func (w *Window) makeFileModal(parent nodeRef, p FilePrompt, receive func(string)) (m *fileModal, err error) {
	m = &fileModal{w: w, prompt: p, receive: receive, dirty: true, selected: p.InitialName}
	if p.Message == "" {
		if err = m.readDirectory(p.Directory); err != nil {
			return nil, err
		}
		m.styles, err = p.Styles.FileControlStyles(p.Mode != gfc.MenuLoad)
		if err != nil {
			return nil, err
		}
		m.fields, err = w.fileFieldMetrics(m.styles, *p.Text)
		if err != nil {
			return nil, err
		}
	}
	sc := scene{w: w}
	m.root = sc.add(parent, "CanvasLayer")
	if sc.err != nil {
		return nil, sc.err
	}
	keep := m
	defer func() {
		if err != nil {
			err = errors.Join(err, keep.Close())
		}
	}()
	sc.set(m.root, "set_layer", 1)
	m.shield = sc.add(m.root, "Control")
	sc.set(m.shield, "set_anchors_and_offsets_preset", 15)
	sc.set(m.shield, "set_mouse_filter", 0)
	m.extentHandle = cgo.NewHandle(func(string) { keep.dirty = true })
	sc.listenText(m.shield, "resized", false, m.extentHandle)
	if sc.err != nil {
		return nil, sc.err
	}
	if p.Message != "" {
		if err = m.mountFileMessage(); err != nil {
			return nil, err
		}
		return m, nil
	}
	if err = m.rebuild(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *fileModal) Close() error {
	if m == nil || m.root == nil {
		return nil
	}
	if err := m.w.check(); err != nil {
		return err
	}
	m.complete = true
	if err := m.notice.Close(); err != nil {
		return err
	}
	if err := m.tables.Close(); err != nil {
		return err
	}
	if err := m.controls.releaseMenuScrolls(m.priorScroll); err != nil {
		return err
	}
	if err := m.controls.Close(); err != nil {
		return err
	}
	m.w.destroySceneNode(m.root)
	m.root = nil
	if m.extentHandle != 0 {
		m.extentHandle.Delete()
		m.extentHandle = 0
	}
	return nil
}

func (m *fileModal) bind(s *scene, node nodeRef, signal string, arg bool, use func(string)) {
	h := cgo.NewHandle(use)
	s.tree.textSignals = append(s.tree.textSignals, h)
	s.listenText(node, signal, arg, h)
}

func (m *fileModal) deferAction(fn func()) {
	if !m.complete && m.notice == nil && m.action == nil {
		m.action = fn
	}
}

func (m *fileModal) finish(path string) {
	if m.complete {
		return
	}
	m.complete = true
	if worldLoadTraceEnabled {
		observeWorldLoad("Window", "modal-finish", map[string]any{"Path": path, "Cancelled": path == "", "Mode": m.prompt.Mode, "Save": m.prompt.Save})
	}
	m.receive(path)
}

func (m *fileModal) choose(name string) {
	if worldLoadTraceEnabled {
		observeWorldLoad("Window", "choose-enter", map[string]any{"Name": name, "Directory": m.list.Directory, "Mode": m.prompt.Mode, "Save": m.prompt.Save})
	}
	if name == "" {
		return
	}
	path, err := m.list.Resolve(name)
	if err != nil {
		m.refuse(err)
		return
	}
	information, err := os.Stat(path)
	if err == nil && information.IsDir() {
		m.navigate(path)
		return
	}
	if m.prompt.Save {
		suffix := m.prompt.Extension
		if !strings.EqualFold(filepath.Ext(path), suffix) {
			path += suffix
		}

		directory, base := filepath.Split(path)
		directory, err = filepath.EvalSymlinks(directory)
		if err != nil {
			m.refuse(err)
			return
		}
		path = filepath.Join(directory, base)
		m.finish(path)
		return
	}
	if err != nil {
		m.refuse(err)
		return
	}
	if !information.Mode().IsRegular() {
		m.refuse(fmt.Errorf("%s is not a regular file", path))
		return
	}
	m.finish(path)
}
func (m *fileModal) refuse(err error) {
	if worldLoadTraceEnabled {
		observeWorldLoad("Window", "choose-refused", map[string]any{"Mode": m.prompt.Mode, "Error": err.Error()})
	}

	s := scene{w: m.w}
	s.set(m.controls.root, "set_process_mode", 4)
	s.set(m.controls.root, "set_focus_behavior_recursive", 1)
	if s.err != nil {
		m.failure = s.err
		return
	}
	notice := FilePrompt{Message: err.Error(), Styles: m.prompt.Styles, Text: m.prompt.Text}
	if !m.prompt.Save && errors.Is(err, os.ErrNotExist) && notice.Text.FileNotExist != "" {
		notice.MessageTitle, notice.Message = notice.Text.Warning, notice.Text.FileNotExist
	}
	m.notice, m.failure = m.w.OpenFileDialog(notice, func(string) { m.noticeDone = true })
}

const computerLabel = "My Computer"

func (m *fileModal) folderText() string {
	if m.list.AtComputer {
		return computerLabel
	}
	return m.prompt.Folders.Shown(m.list.Directory)
}

func (m *fileModal) showComputer() {

	m.list = gfc.FileList{AtComputer: true, Column: gfc.FileModified}
	m.refreshDirectory()
}

func (m *fileModal) readDirectory(directory string) error {
	if err := m.list.Read(directory, m.prompt.Extension); err != nil {
		return err
	}
	if m.prompt.Mode == gfc.MenuLoad && !m.prompt.Save && m.list.Directory == m.prompt.Directory {
		m.list.AddShortcuts(m.prompt.Shortcuts)
	}
	return nil
}

func (m *fileModal) navigate(directory string) {
	if strings.EqualFold(directory, computerLabel) && m.tables.computer.directories[""] != nil {
		m.showComputer()
		return
	}
	if !filepath.IsAbs(directory) {
		var err error
		directory, err = m.list.Resolve(directory)
		if err != nil {
			m.refuse(err)
			return
		}
	}

	resolved, err := filepath.EvalSymlinks(directory)
	if err == nil {
		err = m.readDirectory(resolved)
	}
	if err != nil {
		m.refuse(err)
		return
	}
	m.refreshDirectory()
}

func (m *fileModal) refreshDirectory() {
	s := scene{w: m.w}
	s.set(m.path, "set_text", m.folderText())

	if s.err != nil {
		m.failure = s.err
		return
	}
	m.failure = m.tables.Refresh(m.bounds, "")
}

func (m *fileModal) setName(name string) {
	m.selected = name
	s := scene{w: m.w}
	s.set(m.name, "set_text", name)
	s.set(m.confirm, "set_disabled", name == "")
	if s.err != nil {
		m.failure = s.err
	}
}

func (m *fileModal) Poll() error {
	if m == nil || m.complete {
		return nil
	}
	if m.noticeDone {
		m.noticeDone = false
		if err := m.notice.Close(); err != nil {
			return err
		}
		m.notice = nil
		s := scene{w: m.w}
		s.set(m.controls.root, "set_focus_behavior_recursive", 0)
		s.set(m.controls.root, "set_process_mode", 0)
		s.set(m.name, "grab_focus")
		if s.err != nil {
			return s.err
		}
	}
	if m.notice != nil {
		return m.notice.Poll()
	}
	if m.prompt.Message != "" {
		return m.pollFileMessage()
	}

	if err := m.tables.Poll(); err != nil {
		return err
	}
	if m.failure != nil {
		return m.failure
	}
	if m.complete || m.notice != nil {
		return nil
	}
	if m.dirty {
		if err := m.rebuild(); err != nil {
			return err
		}
	}
	if m.dirty {
		return nil
	}
	if worldLoadTraceEnabled {
		m.traceFileReadiness()
	}
	if f := m.action; f != nil {
		m.action = nil
		f()
	}
	if m.failure != nil {
		return m.failure
	}
	if m.complete {
		return nil
	}
	s := scene{w: m.w, tree: m.controls}
	return s.fileTablePaint()
}

func (m *fileModal) keys(s *scene, node nodeRef) {
	s.modalCancel(node, worldLoadTraceEnabled, func() { m.deferAction(func() { m.finish("") }) })
}

func (s *scene) modalCancel(node nodeRef, trace bool, cancel func()) {

	const keyRelay = `extends Control
signal world_key(event)
func _input(event: InputEvent) -> void:
 if event is InputEventKey and event.is_action_pressed('ui_cancel',false,true):
  get_viewport().set_input_as_handled()
  world_key.emit(event)
`
	relay := keyRelay
	if trace {

		relay += " trace_file_edge(event, false)\n" + fileEdgeObserver
	}

	handle := cgo.NewHandle(func(v GroundEvent) {
		if v.Key == "KB_ESCAPE" && v.Pressed {
			cancel()
		}
	})
	s.tree.textSignals = append(s.tree.textSignals, handle)
	script := C.CString(relay)
	defer C.free(unsafe.Pointer(script))
	var fail C.x5_win_error
	if C.x5_control_pointer(s.w.native, unsafe.Pointer(node), C.uintptr_t(handle), script, 0, &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
		return
	}
	s.set(node, "set_process_input", true)
}

func (m *fileModal) rebuild() error {
	m.dirty = false
	s := scene{w: m.w}
	box := s.observedRect(m.shield)
	if s.err != nil {
		return s.err
	}
	if box[2] <= 0 || box[3] <= 0 {

		m.dirty = true
		return nil
	}
	parent := gfc.Rect{Width: int32(box[2]), Height: int32(box[3])}
	outer, err := gfc.ChooserOuter(parent, m.prompt.Mode != gfc.MenuLoad)
	if err != nil {
		return err
	}
	if m.maximized {
		outer = parent
	}
	selected, err := m.tables.selectedFile()
	if err != nil {
		return err
	}
	view, err := m.tables.viewState()
	if err != nil {
		return err
	}
	input, err := m.inputState()
	if err != nil {
		return err
	}
	if err = m.tables.Close(); err != nil {
		return err
	}
	m.tables = nil
	if err = m.controls.Close(); err != nil {
		return err
	}
	m.controls = &DialogTree{window: m.w, root: s.add(m.shield, "Control")}
	if s.err != nil {
		return s.err
	}
	s.tree = m.controls
	panel := m.controls.root
	s.place(panel, outer)
	s.set(panel, "set_clip_contents", true)
	m.keys(&s, panel)
	width, height := outer.Width, outer.Height
	frame, err := m.drawFrame(&s, panel, width, height)
	if err != nil {
		return err
	}
	fields, err := gfc.PlaceChooserFields(frame.Client, *m.prompt.Text, m.fields)
	if err != nil {
		return err
	}
	first, err := gfc.ChooserInitialSplit(fields.Rows.Selection.Width, 8)
	if err != nil {
		return err
	}
	m.bounds, err = gfc.ChooserSplitTables(fields.Rows.Selection, first, 8, 0, m.styles.TableMetrics)
	if err != nil {
		return err
	}
	if err = m.drawFields(&s, panel, fields); err != nil {
		return err
	}
	view.root = m.prompt.Folders
	m.tables, err = s.newFileTables(panel, m.bounds, *m.prompt.Text, m.prompt.Styles, m.styles, &m.list, selected, view, fileTableCallbacks{
		Directory: func(v string) { m.deferAction(func() { m.navigate(v) }) },
		Computer:  func() { m.deferAction(m.showComputer) },
		Selected:  m.setName,
		Accept:    func(v string) { m.deferAction(func() { m.choose(v) }) },
		Sort: func(col gfc.FileColumn) {
			m.deferAction(func() {
				selected, err := m.tables.selectedFile()
				if err != nil {
					m.failure = err
					return
				}
				if err := m.list.SelectColumn(col); err != nil {
					m.failure = err
					return
				}
				m.failure = m.tables.Refresh(m.bounds, selected)
			})
		},
	})
	if err != nil {
		return err
	}
	if worldLoadTraceEnabled {
		m.bind(&s, panel, "file_edge", true, func(record string) { m.traceFileSignal("file-left-edge", record) })
		m.bind(&s, panel, "file_activation", true, func(record string) { m.traceFileSignal("file-item-activated", record) })
		status := s.integer(panel, "trace_file_tree", m.tables.files)
		if s.err != nil {
			return s.err
		}
		if status != 0 {
			return fmt.Errorf("FileChooser signal observer connection: %d", status)
		}
	}
	m.restoreInput(&s, input)
	return s.err
}
