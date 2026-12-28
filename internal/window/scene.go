//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime/cgo"
	"slices"
	"unsafe"
)

type nodeRef unsafe.Pointer
type rgba struct{ R, G, B, A float32 }
type vec2 struct{ X, Y float32 }
type vec3 struct{ X, Y, Z float32 }

type vec4 [4]float32

func vec4FromWords(words [4]uint32) vec4 {
	return vec4{math.Float32frombits(words[0]), math.Float32frombits(words[1]), math.Float32frombits(words[2]), math.Float32frombits(words[3])}
}

type scene struct {
	previous      *DialogTree
	disabledCells map[disabledCellID]disabledCellState
	pulseCells    map[disabledCellID]pulseCellState
	tree          *DialogTree

	paintFrame *gfc.Frame
	w          *Window
	err        error

	nativeGuard func() error
	retainChild func(id, parentID uint64)
	chooser     *nativeSceneScope
}

func (s *scene) checkNativeGuard() bool {
	if s.err == nil {
		s.err = errors.Join(s.tree.nativeError(), s.previous.nativeError())
	}
	if s.err == nil && s.nativeGuard != nil {
		s.err = s.nativeGuard()
	}
	return s.err == nil
}

func (w *Window) destroySceneNode(n nodeRef) error {
	if n == nil {
		return nil
	}
	err := w.withNativeCall(func() { C.x5_scene_destroy(w.native, unsafe.Pointer(n)) })
	if err != nil && w.guiFailure == nil {
		w.guiFailure = err
	}
	return err
}

func (s *scene) make(class string) nodeRef {
	if !s.checkNativeGuard() {
		return nil
	}
	field := C.CString(class)
	defer C.free(unsafe.Pointer(field))
	var ptr unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_make(s.w.native, field, &ptr, &failure) == 0 {
		s.err = fmt.Errorf("create %s: %s", class, C.GoString(&failure.text[0]))
	}
	return nodeRef(ptr)
}

type sceneCallBuffer struct {
	shaderStatus  C.int32_t
	targetID      C.uint64_t
	targetProfile C.int
	visible       C.int
	matrix        [12]float32
	materials     []C.x5_normal_target
	textureLevels []*C.x5_texture
	textureSpans  []C.x5_texture_span
	args          []C.x5_scene_arg
	method        []byte
	failure       C.x5_win_error
	out           unsafe.Pointer
}

func (s *scene) setNormalRows(part *spatialPart, rows [3][3]float32, normalize bool) {
	if !s.checkNativeGuard() {
		return
	}
	if p := part.rigidPose; p != nil && p.page != nil {
		p.setPageNormals(rows, normalize)
		if !p.cpuOnly {
			return
		}
	}
	buf := s.w.borrowSceneCall("", 0)
	defer s.w.releaseSceneCall(buf)
	for i := range rows {
		copy(buf.matrix[i*3:], rows[i][:])
	}
	part.eachCurrentMaterial(func(m nodeRef) {
		packed, unlit := part.normalPass(m)
		if unlit {
			return
		}
		receiver := C.x5_normal_target{material: unsafe.Pointer(m)}
		if packed {
			receiver.packed = 1
		}
		buf.materials = append(buf.materials, receiver)
	})
	if len(buf.materials) == 0 {
		return
	}
	var flag, ok C.int
	if normalize {
		flag = 1
	}
	err := s.w.withNativeCall(func() {
		ok = C.x5_scene_normal_rows(s.w.native, &buf.materials[0], C.size_t(len(buf.materials)),
			(*C.float)(unsafe.Pointer(&buf.matrix[0])), flag, &buf.failure)
	})
	if ok == 0 {
		s.err = fmt.Errorf("normal rows: %s", C.GoString(&buf.failure.text[0]))
	}
	s.err = errors.Join(s.err, err)
	s.checkNativeGuard()
}

func (w *Window) borrowSceneCall(name string, count int) *sceneCallBuffer {
	var b *sceneCallBuffer
	if n := len(w.sceneBuffers); n != 0 {
		b = w.sceneBuffers[n-1]
		w.sceneBuffers = w.sceneBuffers[:n-1]
	} else {
		b = new(sceneCallBuffer)
	}
	b.method = append(append(b.method[:0], name...), 0)
	b.args = slices.Grow(b.args[:0], count)[:count]
	return b
}

func (b *sceneCallBuffer) appendText(i int, text string) {
	a := &b.args[i]
	a.kind = C.X5_SCENE_TEXT
	a.number = C.int64_t(len(b.method))
	a.length = C.size_t(len(text))
	b.method = append(append(b.method, text...), 0)
}

func (w *Window) releaseSceneCall(b *sceneCallBuffer) {
	clear(b.args)
	clear(b.materials)
	b.materials = b.materials[:0]
	clear(b.textureLevels)
	b.textureLevels = b.textureLevels[:0]
	b.textureSpans = b.textureSpans[:0]
	b.out = nil
	b.failure.text[0] = 0
	w.sceneBuffers = append(w.sceneBuffers, b)
}

func (s *scene) call(node nodeRef, name string, integer *C.int64_t, values ...any) {
	if !s.checkNativeGuard() {
		return
	}
	buf := s.w.borrowSceneCall(name, len(values))
	defer s.w.releaseSceneCall(buf)
	args := buf.args
	for i, value := range values {
		a := &args[i]
		switch v := value.(type) {
		case int:
			a.kind = C.X5_SCENE_INT
			a.number = C.int64_t(v)
		case int32:
			a.kind = C.X5_SCENE_INT
			a.number = C.int64_t(v)
		case bool:
			a.kind = C.X5_SCENE_BOOL
			if v {
				a.number = 1
			}
		case float64:
			a.kind = C.X5_SCENE_REAL
			a.real = C.double(v)
		case vec3:
			a.kind = C.X5_SCENE_VEC3
			a.x = C.float(v.X)
			a.y = C.float(v.Y)
			a.z = C.float(v.Z)
		case vec4:
			a.kind = C.X5_SCENE_VEC4
			a.x, a.y, a.z, a.w = C.float(v[0]), C.float(v[1]), C.float(v[2]), C.float(v[3])
		case rgba:
			a.kind = C.X5_SCENE_COLOR
			a.x, a.y, a.z, a.w = C.float(v.R), C.float(v.G), C.float(v.B), C.float(v.A)
		case vec2:
			a.kind = C.X5_SCENE_VEC2
			a.x = C.float(v.X)
			a.y = C.float(v.Y)
		case string:
			buf.appendText(i, v)
		case nodeRef:
			a.kind = C.X5_SCENE_NODE
			a.node = unsafe.Pointer(v)
		default:
			s.err = fmt.Errorf("unsupported %s argument %T", name, v)
			return
		}
	}

	var ok C.int
	callErr := s.w.withNativeCall(func() {
		method := (*C.char)(unsafe.Pointer(unsafe.SliceData(buf.method)))
		ok = C.x5_scene_call(s.w.native, unsafe.Pointer(node), method, C.size_t(len(buf.method)), unsafe.SliceData(args), C.size_t(len(args)), integer, &buf.failure)
	})
	if ok == 0 {
		s.err = fmt.Errorf("%s: %s", name, C.GoString(&buf.failure.text[0]))
	}
	s.err = errors.Join(s.err, callErr)
	s.checkNativeGuard()
}

func (s *scene) connectControl(source nodeRef, signal string, target nodeRef, method string) {
	if s.err != nil {
		return
	}
	sig, fun := C.CString(signal), C.CString(method)
	defer C.free(unsafe.Pointer(sig))
	defer C.free(unsafe.Pointer(fun))
	var failure C.x5_win_error
	if C.x5_control_connect(s.w.native, unsafe.Pointer(source), sig, unsafe.Pointer(target), fun, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
}

func (s *scene) borrowedNode(n nodeRef, getter string) nodeRef {
	return s.borrowObject(n, getter, false)
}

func (s *scene) borrowedNullableNode(n nodeRef, getter string) nodeRef {
	return s.borrowObject(n, getter, true)
}

func (s *scene) borrowObject(n nodeRef, getter string, nullable bool) nodeRef {
	if s.err != nil {
		return nil
	}
	buf := s.w.borrowSceneCall(getter, 0)
	defer s.w.releaseSceneCall(buf)
	name := (*C.char)(unsafe.Pointer(unsafe.SliceData(buf.method)))
	var ok C.int
	if nullable {
		ok = C.x5_scene_borrow_nullable_node(s.w.native, unsafe.Pointer(n), name, &buf.out, &buf.failure)
	} else {
		ok = C.x5_scene_borrow_node(s.w.native, unsafe.Pointer(n), name, &buf.out, &buf.failure)
	}
	if ok == 0 {
		s.err = fmt.Errorf("%s: %s", getter, C.GoString(&buf.failure.text[0]))
		return nil
	}
	return nodeRef(buf.out)
}

func (s *scene) focusOwner(n nodeRef) nodeRef {
	if s.err != nil {
		return nil
	}
	var out unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_focus_owner(s.w.native, unsafe.Pointer(n), &out, &failure) == 0 {
		s.err = fmt.Errorf("read native focus: %s", C.GoString(&failure.text[0]))
	}
	return nodeRef(out)
}

func (s *scene) integer(node nodeRef, name string, args ...any) int {
	var n C.int64_t
	s.call(node, name, &n, args...)
	return int(n)
}

func (s *scene) text(node nodeRef) string {
	if s.err != nil {
		return ""
	}
	var out *C.char
	var length C.size_t
	var failure C.x5_win_error
	ok := C.x5_scene_text(s.w.native, unsafe.Pointer(node), &out, &length, &failure)
	defer C.free(unsafe.Pointer(out))
	if ok == 0 {
		s.err = fmt.Errorf("get_text: %s", C.GoString(&failure.text[0]))
		return ""
	}
	n := int(length)
	if n < 0 || C.size_t(n) != length {
		s.err = errors.New("get_text: length exceeds Go string capacity")
		return ""
	}
	return string(unsafe.Slice((*byte)(unsafe.Pointer(out)), n))
}

func (s *scene) set(node nodeRef, name string, args ...any) { s.call(node, name, nil, args...) }
func (s *scene) add(parent nodeRef, class string) nodeRef {
	n := s.make(class)
	if n == nil {
		return nil
	}
	if s.retainChild != nil {

		read := scene{w: s.w}
		id := uint64(read.integer(n, "get_instance_id"))
		parentID := uint64(read.integer(parent, "get_instance_id"))
		s.retainChild(id, 0)
		s.err = errors.Join(s.err, read.err)
		s.applyFont(n, class)
		s.set(parent, "add_child", n)
		s.retainChild(id, parentID)
		s.checkNativeGuard()
		if s.err != nil {

			return nil
		}
		return n
	}

	s.applyFont(n, class)
	s.set(parent, "add_child", n)
	if s.err != nil {
		C.x5_scene_destroy(s.w.native, unsafe.Pointer(n))
		return nil
	}
	return n
}

var widgetClass = map[string]string{
	"ListBox": "Control", "TabItem": "VBoxContainer", "VBox": "VBoxContainer", "HBox": "HBoxContainer", "Panel": "MarginContainer", "TitledPanel": "MarginContainer", "Spinner": "Control", "ScrollPanel": "ScrollContainer", "Spacer": "Control", "HSeparator": "Control", "VSeparator": "Control", "Label": "Label", "Image": "TextureRect", "CheckBox": "CheckBox", "RadioButton": "CheckBox", "Button": "Button", "DropDown": "OptionButton", "Edit": "LineEdit", "HSlider": "HSlider", "VSlider": "VSlider",
}

func (t *DialogTree) ReplacementReason() string { return t.replacementReason }

type DialogTree struct {
	hudMessages              screenHelp
	hudStatus                hudStatusLayer
	activityTargets          map[activityRef]nodeRef
	replacementReason        string
	menuScrolls              []*tabSourceScroll
	screenScrolls            []*tabSourceScroll
	staticTips               staticToolTips
	multiLists               []multiListView
	attachmentReflows        map[uint64]*screenAttachmentReflow
	pendingAttachmentReflows map[uint64]bool

	staticEdits      []*staticEdit
	screenLayers     map[uint64]screenLayer
	drawFocus        []*screenFocusBorrow
	slotOrders       map[uint64]screenSlots
	resolutionChild  *resolutionChild
	bars             map[gfc.PaintTarget]*barVisual
	barOrder         []*barVisual
	graphs           map[gfc.PaintTarget]*graphView
	drawings         map[gfc.PaintTarget]*lineCanvas
	drawingOrder     []*lineCanvas
	labels           map[gfc.PaintTarget]nodeRef
	actionText       map[gfc.PaintTarget]actionTextLeaf
	hiddenCaptions   map[pointCaption]bool
	pointSizes       map[string]pointSize
	hoverTargets     map[nodeRef]*gfc.Input
	modelControls    map[nodeRef]struct{}
	models           []*privateModel
	portraits        []*screenPortrait
	speakers         []*speakerPortrait
	projections      []projectedPortrait
	flags            []*screenFlag
	transfers        []subtreeTransfer
	panelPaint       map[panelKey]panelPaint
	fixedPaint       map[fixedPaintKey]fixedPaint
	tableCaptions    map[tableCaptionKey]tableCaption
	simpleTables     map[nodeRef]simpleTableHit
	tableInners      []*tableInnerVisual
	tableViews       []*tableView
	textListRows     []*tableRowBackground
	tableInks        []*tableInkGroup
	textListEnsures  []textListEnsure
	textListScrolls  []*textListScroll
	plots            []*plotViewport
	maps             []*screenMinimap
	videos           []*videoControl
	movies           []*screenMovie
	atStep           uint64
	scrolls          []scrollNode
	scrollPositions  map[controlKey]scrollPosition
	pullDowns        map[sliderKey]*pullDownButton
	sliders          map[sliderKey]*sliderVisual
	buttons          []*buttonVisual
	highlights       map[nodeRef]nodeRef
	eyes             []endEye
	endMessages      []nodeRef
	help             []*screenHelp
	baseTextures     int
	baseWidgets      int
	popup            *DialogTree
	tabMount         *tabMount
	formPositions    map[uint64]*formOrigin
	formSurfaces     []*formSurface
	edits            []*editVisual
	formControls     []formControl
	buttonTargets    map[nodeRef]buttonTarget
	disabledCells    []*disabledCellPaint
	pulseCells       []*pulseCellPaint
	screenEdits      map[gfc.PaintTarget]*tabEdit
	tabEdits         map[gfc.PaintTarget]*tabEdit
	pages            map[uint64]*tabPageControl
	tabRoots         map[uint64]nodeRef
	tabValues        map[gfc.PaintTarget]*tabValueControl
	tabControls      []tabControl
	inputError       error
	retired          bool
	closePending     bool
	closing          bool
	choiceGroups     map[uint64]map[int]*formChoiceGroup
	spins            map[uint64]map[int32]*formSpinState
	pulls            map[uint64]formPullDownGroups
	formPullDowns    map[formPullDownKey]*pullDownButton
	spinControls     []*formSpinBox
	suppressSpinBlur bool
	drafts           map[uint64]map[int32]string
	textSignals      []cgo.Handle
	signal           cgo.Handle
	window           *Window
	root             nodeRef
	tabs             []nodeRef
	frame            *gfc.Frame
	report           SceneReport

	privateSceneDisplays []*privateSceneDisplayBorrow
}

func (t *DialogTree) Close() error {
	if t == nil || t.closing {
		return nil
	}
	if t.root == nil && len(t.privateSceneDisplays) == 0 && len(t.textListScrolls) == 0 && len(t.screenScrolls) == 0 {

		if len(t.drawFocus) != 0 {
			return t.callbackError()
		}
		return nil
	}
	if err := t.window.check(); err != nil {
		return err
	}
	wasMain := t.window.gui == t && !t.retired
	t.retireInput()
	if t.window.nativeCallDepth != 0 {
		if !t.closePending {
			t.closePending = true
			t.window.nativeRetirements = append(t.window.nativeRetirements, t)
			t.inputError = errors.Join(t.inputError, t.retirePullDown(wasMain))
			if err := t.hideRetired(); err != nil {
				t.inputError = errors.Join(t.inputError, err)
			}
		}
		return t.callbackError()
	}
	t.closePending = false
	t.closing = true
	defer func() { t.closing = false }()
	drawingErr := t.retirePullDown(wasMain)

	drawingErr = errors.Join(drawingErr, t.hudStatus.art.release(nil))
	t.hudStatus = hudStatusLayer{}
	if popup := t.popup; popup != nil {
		drawingErr = errors.Join(drawingErr, popup.Close(), popup.callbackError())
		t.popup = nil
	}
	if m := t.tabMount; m != nil {
		drawingErr = errors.Join(drawingErr, t.window.destroySceneNode(m.ordinary))
		drawingErr = errors.Join(drawingErr, t.window.destroySceneNode(m.modal))
		drawingErr = errors.Join(drawingErr, t.window.destroySceneNode(m.aboveHUD))
		m.ordinary, m.modal, m.aboveHUD = nil, nil, nil
		if err := m.closeSourceScrollChildren(t.window); err != nil {

			t.inputError = errors.Join(t.inputError, drawingErr, err)
			return t.callbackError()
		}
		if m.signal != 0 {
			m.signal.Delete()
		}
		t.tabMount = nil
	}
	for _, canvas := range t.drawingOrder {
		drawingErr = errors.Join(drawingErr, canvas.close())
	}
	t.screenEdits = nil
	t.graphs = nil
	t.drawings = nil
	t.drawingOrder = nil
	t.bars, t.barOrder = nil, nil
	if t.root != nil {
		drawingErr = errors.Join(drawingErr, t.closeRoot())
	}
	for _, list := range t.textListScrolls {
		if err := list.client.closeChildren(t.window); err != nil {
			t.inputError = errors.Join(t.inputError, drawingErr, err)
			return t.callbackError()
		}
	}
	t.textListScrolls = nil
	for _, panel := range t.screenScrolls {
		if err := panel.client.closeChildren(t.window); err != nil {
			t.inputError = errors.Join(t.inputError, drawingErr, err)
			return t.callbackError()
		}
	}
	t.screenScrolls = nil

	drawingErr = errors.Join(drawingErr, t.closePrivateSceneDisplays())
	lookupErr, focusRetirementErr := t.closeDrawFocus()
	drawingErr = errors.Join(drawingErr, lookupErr, focusRetirementErr)
	if lookupErr != nil {

		t.root = nil
		t.inputError = errors.Join(t.inputError, drawingErr)
		t.window.guiFailure = errors.Join(t.window.guiFailure, t.inputError)
		return t.callbackError()
	}
	for _, v := range t.videos {
		v.player.release()
	}
	t.videos = nil
	for _, m := range t.movies {
		m.meshes.release(nil, false)
	}
	t.movies = nil
	for _, m := range t.maps {
		m.release()
	}
	t.maps = nil
	for _, f := range t.flags {
		f.meshes.release(nil, false)
	}
	t.flags = nil
	for _, view := range t.plots {
		view.release(t.window)
	}
	t.plots = nil
	for _, m := range t.models {
		m.figures.release(nil, false)
	}
	t.models = nil
	for _, p := range t.portraits {
		p.meshes.release(nil, false)
	}
	t.portraits = nil
	for _, p := range t.speakers {
		p.meshes.release(nil, false)
	}
	t.speakers = nil
	if t.signal != 0 {
		t.signal.Delete()
		t.signal = 0
	}
	for _, h := range t.textSignals {
		h.Delete()
	}
	t.textSignals = nil
	t.root = nil
	t.tabs = nil
	t.tabEdits, t.tabValues, t.tabControls = nil, nil, nil
	t.frame = nil
	t.labels = nil
	t.endMessages = nil
	t.staticTips = staticToolTips{}
	t.actionText = nil
	t.hiddenCaptions = nil
	t.pointSizes = nil
	t.staticEdits = nil
	t.multiLists = nil
	t.disabledCells = nil
	t.pulseCells = nil
	t.attachmentReflows = nil
	t.pendingAttachmentReflows = nil
	t.help = nil
	t.buttonTargets = nil
	t.hoverTargets = nil
	t.modelControls = nil
	t.tableInners = nil
	t.tableViews = nil
	t.textListRows = nil
	t.tableInks = nil

	if parent := t.window.gui; parent != nil && parent.popup == t {
		parent.popup = nil
	}
	return errors.Join(drawingErr, t.callbackError())
}

func (t *DialogTree) Observe() (SceneReport, error) {
	return t.observe(nil)
}

type SceneObservation struct {
	live, idle []SceneTexture
}

func (b *SceneObservation) publish(textures []SceneTexture) {
	clear(b.live)
	b.idle, b.live = b.live[:0], textures
}

func (b *SceneObservation) Observe(t *DialogTree) (SceneReport, error) {
	report, err := t.observe(b)
	if err != nil {
		clear(b.idle[:cap(b.idle)])
		return SceneReport{}, err
	}
	b.publish(report.Textures)
	return report, nil
}

func (t *DialogTree) observe(buffers *SceneObservation) (SceneReport, error) {
	if !t.alive() {
		return SceneReport{}, errors.New("no live GFC tree")
	}
	if err := t.window.check(); err != nil {
		return SceneReport{}, err
	}
	if t.popup.alive() && t.popup.inputError != nil {
		return SceneReport{}, t.popup.inputError
	}
	if t.inputError != nil {
		return SceneReport{}, t.inputError
	}
	report := t.report
	if buffers != nil {
		report.Textures = append(buffers.idle[:0], report.Textures...)
	} else {
		report.Textures = slices.Clip(report.Textures)
	}
	report.PendingGraphics = slices.Clip(report.PendingGraphics)
	if popup := t.popup; popup.alive() {
		report.Forms = popup.report.Forms
		report.PendingGraphics = append(report.PendingGraphics, popup.report.PendingGraphics...)
		report.Widgets += popup.report.Widgets
		report.Textures = append(report.Textures, popup.report.Textures...)
	}
	for _, tree := range []*DialogTree{t, t.popup} {
		if !tree.alive() {
			continue
		}
		for _, canvas := range tree.drawingOrder {
			if canvas.art != "" {
				report.Textures = append(report.Textures, canvas.texture)
			}
		}
		for _, bar := range tree.barOrder {
			for _, part := range bar.parts {
				report.Textures = append(report.Textures, part.textures...)
			}
		}
		for _, edit := range tree.edits {
			report.Textures = append(report.Textures, edit.surface.report.Textures...)
			report.PendingGraphics = append(report.PendingGraphics, edit.surface.report.PendingGraphics...)
			if edit.caret.texture.Path != "" {
				report.Textures = append(report.Textures, edit.caret.texture)
			}
			if edit.caret.pending != "" {
				report.PendingGraphics = append(report.PendingGraphics, edit.style.Name+": "+edit.caret.pending)
			}
		}
		for _, g := range tree.tableInks {
			if g.pending != "" {
				report.PendingGraphics = append(report.PendingGraphics, g.pending)
			}
		}
		for _, row := range tree.textListRows {
			if row.active.paint != nil {
				report.Textures = append(report.Textures, row.active.paint.textures...)
			}
			if row.active.pending != "" {
				report.PendingGraphics = append(report.PendingGraphics, row.active.pending)
			}
		}
		for _, control := range tree.tabValues {
			if v := control.slider; v != nil {
				report.Textures = append(report.Textures, v.report.Textures...)
				report.PendingGraphics = append(report.PendingGraphics, v.report.PendingGraphics...)
			}
			if c := control.combo; c != nil && c.current != nil {
				report.Textures = append(report.Textures, c.current.body.textures...)
				report.Textures = append(report.Textures, c.current.arrow.textures...)
			}
		}
		for _, table := range tree.tableViews {
			report.Textures = append(report.Textures, table.decorReport.Textures...)
			report.PendingGraphics = append(report.PendingGraphics, table.decorReport.PendingGraphics...)
		}
		for _, inner := range tree.tableInners {
			report.Textures = append(report.Textures, inner.report.Textures...)
			report.PendingGraphics = append(report.PendingGraphics, inner.report.PendingGraphics...)
		}
		for _, f := range tree.formSurfaces {
			report.Textures = append(report.Textures, f.report.Textures...)
			report.PendingGraphics = append(report.PendingGraphics, f.report.PendingGraphics...)
		}
		if tree.tabMount != nil {
			for _, skin := range tree.tabMount.skins {
				report.Textures = append(report.Textures, skin.report.Textures...)
				report.PendingGraphics = append(report.PendingGraphics, skin.report.PendingGraphics...)
			}
		}
		for _, button := range tree.buttons {
			if fixed := button.fixed; fixed != nil {
				report.Textures = append(report.Textures, fixed.report.Textures...)
				report.PendingGraphics = append(report.PendingGraphics, fixed.report.PendingGraphics...)
			}
			if flow := button.flow; flow != nil {
				report.Textures = append(report.Textures, flow.report.Textures...)
				report.PendingGraphics = append(report.PendingGraphics, flow.report.PendingGraphics...)
			}
		}
	}
	s := scene{w: t.window}
	for _, c := range t.staticEdits {
		state := c.state
		var scroll [2]StaticScrollReport
		for axis, m := range c.middle {
			if m == nil || !c.barVisible(axis) {
				continue
			}
			part := &scroll[axis]
			part.Geometry, part.Range = state.Scroll[axis].Geometry, state.Scroll[axis].Range
			part.Bar, part.Middle, part.Grip = s.observedRect(c.bar[axis]), s.observedRect(m.node), s.observedRect(m.grip)
			part.GripState = m.gripSkin.name
			if m.gripSkin.active != nil {
				report.Textures = append(report.Textures, m.gripSkin.active.textures...)
			}
			for i := range m.shaft {
				part.ShaftState[i] = m.shaft[i].name
				if m.shaft[i].active != nil {
					report.Textures = append(report.Textures, m.shaft[i].active.textures...)
				}
			}
			if p := t.window.staticScrollPress; p != nil && p.key == c.target() && p.axis == axis {
				part.Captured, part.Dragging, part.PageForward, part.PageActive = true, p.drag != nil, p.forward, p.pageActive
				if p.drag != nil {
					part.Original = [2]int32{p.drag.OriginalValue, p.drag.OriginalPixel}
					part.Tracking = [2]int32{p.drag.TrackingValue, p.drag.TrackingPixel}
				}
			}
		}
		report.StaticEdits = append(report.StaticEdits, StaticEditReport{Scroll: scroll, Caption: c.widget.Text, Widget: c.widget.Name, Owner: c.key.screen, Allocation: c.key.allocation, Bounds: s.observedRect(c.root), Full: state.Full, Client: state.Client, Content: state.Content, Offset: state.Offset, Bars: state.Bars, Pending: state.Pending})
	}
	for _, list := range t.multiLists {
		report.Textures = append(report.Textures, list.textures...)
		r := list.report
		r.Bounds = s.observedRect(list.node)
		r.Scroll = [2]int{s.integer(list.node, "get_h_scroll"), s.integer(list.node, "get_v_scroll")}
		report.MultiLists = append(report.MultiLists, r)
	}
	for _, m := range t.models {
		report.Textures = append(report.Textures, m.lateReport.Textures...)
		report.PendingGraphics = append(report.PendingGraphics, m.lateReport.PendingGraphics...)
		r := m.report
		r.Visible = s.integer(m.root, "is_visible_in_tree") != 0
		r.Angle = m.angle
		report.Models = append(report.Models, r)
	}
	for _, p := range t.portraits {
		r := p.report
		r.Visible = s.integer(p.root, "is_visible_in_tree") != 0
		r.Time = float32(p.elapsed)
		report.Portraits = append(report.Portraits, r)
	}
	for _, f := range t.flags {
		v := f.report
		v.Visible = s.integer(f.root, "is_visible_in_tree") != 0
		v.Time = f.elapsed
		report.Flags = append(report.Flags, v)
	}
	for _, c := range t.videos {
		p := c.player
		report.Bink = append(report.Bink, BinkReport{Asset: p.source, Frames: p.frames, SourceFrames: p.info.Frames, Width: p.info.Width, Height: p.info.Height, LastPTSNS: p.lastPTS.Nanoseconds(), EOF: p.eof})
	}
	for _, m := range t.movies {
		info := m.report
		info.Time = m.time
		report.Movies = append(report.Movies, info)
	}
	report.Selected = nil
	for _, tab := range t.tabs {
		report.Selected = append(report.Selected, s.integer(tab, "get_current_tab"))
	}
	return report, s.err
}

func (w *Window) Draw(frame *gfc.Frame, previous *DialogTree) (tree *DialogTree, err error) {
	if err := w.check(); err != nil {
		return previous, err
	}
	if w.guiFailure != nil {
		return previous, w.guiFailure
	}
	if previous != w.gui || (previous != nil && (previous.window != w || !previous.alive())) {
		return previous, errors.New("GFC previous tree differs from the accepted Window tree")
	}

	if w.guiDrawEffect != nil || w.nativeCallDepth != 0 || w.nativeDraining {
		return previous, errors.New("GFC Draw requires the outer Window native boundary")
	}
	guard := scene{w: w}
	w.validateGUIRoot(&guard, previous)
	if guard.err != nil {
		return previous, guard.err
	}
	draft, err := w.activity.prepare(frame)
	if err != nil {
		return previous, err
	}
	cells, err := w.disabledCells.prepare(frame)
	if err != nil {
		return previous, err
	}
	pulses, err := w.disabledCells.preparePulses(frame)
	if err != nil {
		return previous, err
	}
	var rootEffect bool
	w.guiDrawEffect = &rootEffect
	defer func() { w.guiDrawEffect = nil }()
	var before *gfc.Frame
	if previous != nil {
		before = previous.frame
	}
	var publishedPopup *DialogTree
	callErr := w.withNativeCall(func() {
		tree, err = w.drawDialogTree(frame, previous, cells, pulses)
		err = errors.Join(err, tree.callbackError())
		if err == nil && tree != nil {
			err = w.applyRequestedTabFocus(frame, before, tree)
			publishedPopup = tree.popup
			if err == nil && draft != nil {
				rootEffect = true
				err = w.activity.present(tree, draft)
			}
		}
	})
	err = errors.Join(err, callErr, w.guiFailure)

	if err == nil && tree != nil {
		if !tree.alive() || w.gui != tree ||
			publishedPopup != nil && (!publishedPopup.alive() || tree.popup != publishedPopup) {
			err = errDialogTreeRetired
		}
		if err == nil {
			err = tree.checkDrawFocus()
		}
		if err == nil {
			err = tree.validateSpatialTargets()
		}
	}
	err = errors.Join(err, tree.callbackError())
	if err == nil && draft != nil {
		if tree == nil {
			err = errActivityProfile
		} else if err = frame.AckActivity(w.activity.accepted); err == nil {
			w.activity.accepted = frame
			w.activity.tail = activityTail{}
		}
	}
	if err != nil && rootEffect {
		if w.guiFailure == nil {
			w.guiFailure = fmt.Errorf("GFC Draw stopped after native root/focus effects: %w", err)
			err = w.guiFailure
		} else if !errors.Is(err, w.guiFailure) {
			err = errors.Join(err, w.guiFailure)
		}
		live := w.gui

		cleanupErr := w.withNativeCall(func() {
			err = errors.Join(err, tree.Close(), previous.Close())
			if live != tree && live != previous {
				err = errors.Join(err, live.Close())
			}

			err = errors.Join(err, w.retireScreenRoots())
		})
		err = errors.Join(err, cleanupErr)
		w.gui = nil
		tree = nil
	}
	if err == nil {
		if tree != nil {
			tree.drawFocus = nil
		}
		w.screenRootFrame = frame
		w.disabledCells.commit(frame, cells)
		w.disabledCells.pulses = pulses
	}
	return tree, err
}

func (w *Window) applyRequestedTabFocus(frame, before *gfc.Frame, tree *DialogTree) error {
	key, requested := frame.TabFocusSince(before)
	if !requested {
		return nil
	}
	if tree.tabMount == nil || tree.tabMount.nodes[key] == nil {
		return fmt.Errorf("missing native Tab focus receiver %v", key)
	}
	node := tree.tabMount.nodes[key]
	s := scene{w: w, tree: tree}
	if s.integer(node, "is_visible_in_tree") != 0 {
		if edit := tree.tabEdits[key]; edit != nil {
			if s.integer(node, "is_editable") == 0 {
				return errors.Join(s.err, tree.callbackError())
			}

			if edit.noAcquire {
				w.noteGUIEffect()
				s.set(node, "set_focus_mode", 2)
			}
		}
		if s.integer(node, "get_focus_mode") != 0 {
			w.noteGUIEffect()
			s.set(node, "grab_focus")
		}
	}
	return errors.Join(s.err, tree.callbackError())
}

func (w *Window) drawDialogTree(frame *gfc.Frame, previous *DialogTree, cells map[disabledCellID]disabledCellState, pulses map[disabledCellID]pulseCellState) (*DialogTree, error) {
	if e := w.check(); e != nil {
		return previous, e
	}
	if err := previous.nativeError(); err != nil {
		return previous, err
	}
	if previous != nil {
		if err := previous.popup.nativeError(); err != nil {
			return previous, err
		}
	}
	if previous != nil && previous.frame == frame {
		return previous, nil
	}
	var replacement string
	rebuildPaint := false
	if previous != nil {
		if retained, err := previous.togglePopup(frame); retained || err != nil {
			return previous, err
		}
		if retained, err := previous.appendScreen(frame); retained || err != nil {
			return previous, err
		}
		decision, err := previous.applyPaint(frame)
		if decision == paintRetained || err != nil {
			return previous, err
		}
		rebuildPaint = decision == paintRebuild
		if rebuildPaint {
			replacement = "paint-preflight"
		} else {
			if retained, err := previous.moveRootLabels(frame); retained || err != nil {
				return previous, err
			}
			retained, reason, err := previous.updateRoots(frame, cells, pulses)
			if retained || err != nil {
				return previous, err
			}
			replacement = reason
		}
		if controlInputTraceEnabled {
			observeControlInput("tree-rebuild", map[string]any{"Tree": controlInputTree(previous), "Revision": frame.Revision(), "Reason": replacement})
		}
	}

	keepTabs := previous != nil && previous.tabMount != nil && (rebuildPaint || frame.SameTabLayer(previous.frame))
	if rebuildPaint || keepTabs {
		if err := previous.validateTabMount(frame); err != nil {
			return previous, err
		}
	}
	positions, err := w.collectScroll(frame, previous)
	if err != nil {
		return previous, err
	}
	roots := frame.ScreenRoots()
	empty := !frame.HasVisibleControls() && len(frame.MountedDialogIDs()) == 0
	if empty && previous == nil && (frame == w.screenRootFrame || len(roots) == 0 && len(w.screenRoots) == 0) {
		w.scrollFrame, w.scrollPositions = frame, positions
		return nil, nil
	}
	selectedTabs, err := previous.selectedPages()
	if err != nil {
		return previous, err
	}
	s := scene{w: w, previous: previous, disabledCells: cells, pulseCells: pulses, nativeGuard: func() error { return w.guiFailure }}
	keepTabFocus := false
	if keepTabs {
		keepTabFocus = previous.tabMount.ownsFocus(&s)
		if s.err != nil {
			return previous, s.err
		}
	}
	var existing *DialogTree
	if previous != nil {
		existing = previous.popup
	}
	var focus *formFocus
	root := s.make("Control")
	if s.err != nil {
		return previous, s.err
	}
	result := &DialogTree{window: w, root: root, frame: frame, report: SceneReport{Revision: frame.Revision()}, replacementReason: replacement}
	result.atStep, result.scrollPositions = w.uiSteps, positions
	s.tree = result
	if w.input != nil {
		result.signal = cgo.NewHandle(&signalTarget{tree: result, frame: frame, inbox: w.input})
	}
	s.set(root, "set_mouse_filter", 2)
	s.set(root, "set_z_index", 1)
	s.set(root, "set_anchors_and_offsets_preset", 15)

	hasModalTabs := frame != nil && frame.HasVisibleModalTab()
	if keepTabs {
		result.prepareRetainedTabs(previous)
	} else {
		var tabRoot nodeRef
		var tabSignal cgo.Handle
		if len(frame.MountedDialogIDs()) > 0 {
			tabRoot = s.make("Control")
			s.set(tabRoot, "set_mouse_filter", 2)
			s.set(tabRoot, "set_z_index", 1)
			s.set(tabRoot, "set_anchors_and_offsets_preset", 15)
			result.tabMount = &tabMount{tree: result, ordinary: tabRoot, layoutBoxes: make(map[gfc.PaintTarget]tabLayoutBox), nodes: make(map[gfc.PaintTarget]nodeRef)}
			if w.input != nil {
				tabSignal = cgo.NewHandle(&signalTarget{tree: result, frame: frame, inbox: w.input})
				result.tabMount.signal = tabSignal
			}
		}
		for _, id := range frame.MountedDialogIDs() {
			if !s.checkNativeGuard() {
				break
			}
			d, _ := frame.Dialog(id)
			parent := tabRoot
			if d.Modal {
				if result.tabMount.modal == nil {
					result.tabMount.modal = s.make("Control")
					s.set(result.tabMount.modal, "set_mouse_filter", 2)
					s.set(result.tabMount.modal, "set_z_index", 1)
					s.set(result.tabMount.modal, "set_anchors_and_offsets_preset", 15)
				}
				parent = s.add(result.tabMount.modal, "Control")
				s.set(parent, "set_anchors_and_offsets_preset", 15)
				s.set(parent, "set_mouse_filter", 0)
				if d.Backdrop.Name != "" {
					skin, err := d.Backdrop.Panel("Default")
					if err != nil {
						result.report.PendingGraphics = append(result.report.PendingGraphics, d.Backdrop.Name+": "+err.Error())
					} else {
						s.trackSurface(&formSurface{frame: parent, skin: &theme.WindowSurface{Layers: skin.Layers}, name: d.Backdrop.Name, dirty: true})
					}
				}
			} else if d.AboveInterface {
				if result.tabMount.aboveHUD == nil {
					result.tabMount.aboveHUD = s.make("Control")
					s.set(result.tabMount.aboveHUD, "set_mouse_filter", 2)
					s.set(result.tabMount.aboveHUD, "set_anchors_and_offsets_preset", 15)
				}
				parent = result.tabMount.aboveHUD
			}
			var panel, tabParent nodeRef
			if d.Native != nil {
				panel = s.add(parent, "Control")
				s.set(panel, "set_clip_contents", true)
				s.set(panel, "set_mouse_filter", 2)
				if d.TakesFocus {
					s.set(panel, "set_mouse_filter", 0)
				}
			} else {
				panel, tabParent = s.tabDialogWindow(parent, id, d)
			}
			if !s.checkNativeGuard() {
				break
			}
			root := panel
			if d.Modal {
				root = parent
			}
			if result.tabRoots == nil {
				result.tabRoots = make(map[uint64]nodeRef)
			}
			result.tabRoots[id] = root
			if d.Disabled {
				s.set(root, "set_visible", false)
			}
			least := vec2{float32(d.Width), float32(d.Height)}
			if d.Native != nil {
				s.place(panel, d.Native.Bounds)
			} else if d.Tool != nil && d.Width > 0 {
				bounds := d.Tool.Bounds
				if w := result.tabMount.windows[id]; w != nil && w.collapsed {
					bounds.Height = w.barHeight
					least.Y = float32(w.barHeight)
				}
				s.set(panel, "set_custom_minimum_size", least)
				s.place(panel, bounds)
			} else if d.Tool != nil {

				s.set(panel, "set_position", vec2{float32(d.WindowX), float32(d.WindowY)})
			} else if d.Positioned {
				s.place(panel, gfc.Rect{X: d.WindowX, Y: d.WindowY, Width: d.Width, Height: d.Height})
			} else {
				s.set(panel, "set_anchors_and_offsets_preset", 8)
				s.set(panel, "set_offset", 0, -float64(d.Width)/2)
				s.set(panel, "set_offset", 1, -float64(d.Height)/2)
				s.set(panel, "set_offset", 2, float64(d.Width)/2)
				s.set(panel, "set_offset", 3, float64(d.Height)/2)
			}
			s.set(panel, "set_custom_minimum_size", least)
			tabs := panel
			if d.Native == nil {
				tabs = s.add(tabParent, "TabContainer")
				s.set(tabs, "set_v_size_flags", 3)
				s.set(tabs, "set_h_size_flags", 3)
				result.tabs = append(result.tabs, tabs)
			}
			result.report.Dialogs++
			expansion := gfc.TabExpansion(d.Nodes)
			boxLayouts := gfc.TabBoxLayouts(d.Nodes)
			sourceDomains, sourceErr := tabSourceDomains(d.Nodes)
			if sourceErr != nil {
				s.err = sourceErr
				break
			}
			sourceOwners, sourceRoots := make(map[int]int), make(map[int]int)
			sourcePanels := make(map[int]int)
			for _, domain := range sourceDomains {
				sourceRoots[domain.owner] = domain.root
				if domain.panel != 0 {
					sourcePanels[domain.panel] = domain.owner
				}
				for _, index := range domain.members {
					sourceOwners[index] = domain.owner
				}
			}
			nodes := make([]nodeRef, len(d.Nodes))
			tabIndex := 0
			radioGroups := make(map[int]*tabRadioGroup)
			for i, n := range d.Nodes {
				class, ok := widgetClass[n.Kind]
				if !ok {
					s.err = fmt.Errorf("unsupported native GFC control %s", n.Kind)
					break
				}
				parent := tabs
				if n.Parent >= 0 {
					if n.Parent >= i {
						s.err = errors.New("invalid GFC parent order")
						break
					}
					parent = nodes[n.Parent]
				}
				if n.Kind == "Label" && n.NamedStyle.Name != "" {
					class = "Control"
				}
				sourceOwner, sourceManaged := sourceOwners[i]
				if n.Kind == "Spacer" && (n.SpacerExtent < 0 || n.SpacerFromTheme && !sourceManaged) {
					class = "MarginContainer"
				}
				layoutParent := parent
				var allocation, margin nodeRef
				box := boxLayouts[i]
				if sourceManaged && box.Active {
					class = "Control"
				}
				if !sourceManaged && box.StyledOwner() && (n.Kind == "HBox" || n.Kind == "VBox") {
					margin = s.add(parent, "MarginContainer")
					allocation = margin
					parent = margin
				}
				if n.Kind == "HSlider" || n.Kind == "VSlider" {
					allocation = s.add(parent, "Control")
					s.set(allocation, "set_mouse_filter", 2)
					s.set(allocation, "set_clip_contents", true)
					parent = allocation
				}
				out := s.add(parent, class)
				if sourceManaged && box.Active {
					s.set(out, "set_mouse_filter", 1)
				}
				if allocation == nil {
					allocation = out
				}
				nodes[i] = out
				result.tabMount.nodes[gfc.PaintTarget{Owner: id, Index: i}] = out

				if n.Kind == "Panel" || n.Kind == "TitledPanel" || n.Kind == "ScrollPanel" || (n.Kind == "TabItem" && box.StyledOwner()) {
					layoutParent = out
					innerParent := out
					sourceRoot, sourceScroll := sourceRoots[i]
					panelOwner, sourcePanel := sourcePanels[i]
					if box.StyledOwner() && !sourceScroll {
						margin = s.add(out, "MarginContainer")
						s.set(margin, "set_h_size_flags", 3)
						s.set(margin, "set_v_size_flags", 3)
						innerParent = margin
					}
					innerClass := "VBoxContainer"
					if sourceScroll || sourcePanel {
						innerClass = "Control"
					}
					nested := s.add(innerParent, innerClass)
					if sourcePanel {
						s.set(nested, "set_mouse_filter", 1)
						scroll := result.tabMount.sourceScrolls[gfc.PaintTarget{Owner: id, Index: panelOwner}]
						scroll.panel = i
						scroll.panelClient = nested
					}
					if sourceScroll {
						s.set(nested, "set_mouse_filter", 1)
						if result.tabMount.sourceScrolls == nil {
							result.tabMount.sourceScrolls = make(map[gfc.PaintTarget]*tabSourceScroll)
						}
						key := gfc.PaintTarget{Owner: id, Index: i}
						result.tabMount.sourceScrolls[key] = s.mountSourceScroll(key, sourceRoot, out, nested, n)
					} else if n.Kind == "ScrollPanel" {
						result.report.PendingGraphics = append(result.report.PendingGraphics, n.Name+": source ScrollPanel content query is not closed for this child domain")
					}
					s.set(nested, "set_h_size_flags", 3)
					s.set(nested, "set_v_size_flags", 3)
					nodes[i] = nested
				}
				if box.Active {
					key := gfc.PaintTarget{Owner: id, Index: i}
					view := tabLayoutBox{content: nodes[i], margin: margin, parent: layoutParent}
					if sourceManaged {
						view.sourceScroll = gfc.PaintTarget{Owner: id, Index: sourceOwner}
					}
					if _, ok := sourceRoots[i]; ok {
						view.sourceScroll = key
					}
					result.tabMount.layoutBoxes[key] = view
					s.applyTabBoxLayout(view, box, false)
				}

				if box.OwnedRoot && n.Parent >= 0 && d.Nodes[n.Parent].Kind == "TabItem" && (n.Kind == "HBox" || n.Kind == "VBox") {
					s.set(allocation, "set_h_size_flags", 3)
					s.set(allocation, "set_v_size_flags", 3)
				}
				var valueControl *tabValueControl
				switch n.Kind {
				case "ListBox":
					s.mountTabList(out, gfc.PaintTarget{Owner: id, Index: i}, n, tabSignal)
				case "TabItem":
					if n.Section || d.Tool != nil {
						scroll := s.add(out, "ScrollContainer")
						s.set(scroll, "set_h_size_flags", 3)
						s.set(scroll, "set_v_size_flags", 3)
						nodes[i] = scroll
						if d.Tool != nil {
							rows := s.add(scroll, "VBoxContainer")
							s.set(rows, "set_h_size_flags", 3)
							nodes[i] = rows
						}
					}
					s.set(tabs, "set_tab_title", tabIndex, n.Text)
					tabIndex++
					result.report.Tabs = append(result.report.Tabs, n.Text)
				case "HSeparator", "VSeparator":
					s.mountTabSeparator(out, gfc.PaintTarget{Owner: id, Index: i}, n)
				case "Spacer":
					if n.SpacerFromTheme && !sourceManaged {
						key := gfc.PaintTarget{Owner: id, Index: n.Parent}
						view, ok := result.tabMount.layoutBoxes[key]
						if !ok || view.content != parent {
							s.err = fmt.Errorf("plain spacer %d lacks native parent Box", i)
							break
						}
						view.plainSpacers = append(view.plainSpacers, out)
						result.tabMount.layoutBoxes[key] = view
						s.applyPlainSpacers(boxLayouts[n.Parent], []nodeRef{out})
					} else if n.SpacerExtent != 0 {
						s.setTabSpacer(out, d.Nodes[n.Parent].Kind == "HBox", n.SpacerExtent, n.SpacerExtent < 0)
					}
				case "Spinner":
					s.mountTabSpin(out, gfc.PaintTarget{Owner: id, Index: i}, n, tabSignal)
				case "Panel", "TitledPanel":
					s.mountTabPanel(out, gfc.PaintTarget{Owner: id, Index: i}, n)
				case "CheckBox", "RadioButton":
					s.set(out, "set_text", n.Text)
					valueControl = &tabValueControl{checkbox: true, maximum: 1}
					if n.NamedStyle.Name != "" {
						skin, err := s.tabToggleIcons(out, n.NamedStyle)
						if err == nil {
							err = s.tabToggleMetrics(out, n.NamedStyle)
						}
						if err == nil {
							err = skin.mountCaption(&s, n)
						}
						if err != nil {
							s.err = err
						}
						valueControl.toggle = skin
					}
					s.set(out, "set_pressed_no_signal", n.Value != 0)
					if valueControl.toggle != nil {
						s.err = errors.Join(s.err, valueControl.toggle.refreshCaption(&s))
					}
					if n.Kind == "RadioButton" {
						key := n.RadioGroup
						group := radioGroups[key]
						if group == nil {
							group = &tabRadioGroup{shown: d.Nodes[key].RadioSelection}
							radioGroups[key] = group
						}
						valueControl.radio = group
						group.members = append(group.members, valueControl)
						valueControl.choice = n.RadioChoice
					}
				case "Button":
					if err := s.tabButton(out, gfc.PaintTarget{Owner: id, Index: i}, n); err != nil {
						s.err = err
					}
				case "Label":
					if n.NamedStyle.Name != "" {
						s.mountTabLabel(out, gfc.PaintTarget{Owner: id, Index: i}, n)
					} else {
						s.set(out, "set_text", n.Text)
					}
				case "Edit":
					s.mountTabEdit(out, gfc.PaintTarget{Owner: id, Index: i}, n, tabSignal, sourceManaged)
				case "DropDown":
					for _, row := range n.Items {
						s.set(out, "add_item", row)
					}
					valueControl = &tabValueControl{dropdown: true, minimum: -1, maximum: int32(len(n.Items) - 1)}
					if n.Section || n.Value >= 0 && int(n.Value) < len(n.Items) {
						s.set(out, "select", valueControl.bounded(n.Value))
					}
				case "HSlider", "VSlider":
					s.set(out, "set_min", float64(n.Minimum))
					s.set(out, "set_max", float64(n.Maximum))
					valueControl = &tabValueControl{minimum: n.Minimum, maximum: n.Maximum, vertical: n.Kind == "VSlider", node: out, allocation: allocation, sliderStyle: n.NamedStyle}
					s.mountTabSliderSkin(valueControl, n, tabSignal)
					s.set(out, "set_value_no_signal", float64(valueControl.position(n.Value)))
				case "Image":
					if n.PortraitModel != "" && n.Bounds != nil {
						var port nodeRef
						port, s.err = s.renderPortrait(out, *n.Bounds, n.PortraitModel, n.PortraitBackdrop, n.PortraitMotion)
						if port != nil || s.err != nil {
							break
						}
					}
					var texture SceneTexture
					texture, s.err = s.attachButtonArt(out, n.Text)
					if s.err == nil {
						result.report.Textures = append(result.report.Textures, texture)

						stretch := 5
						if n.Parent < 0 && n.Bounds != nil {
							s.set(out, "set_expand_mode", 1)
							if n.StretchImage {
								stretch = 0
							}
						}
						if n.Parent >= 0 {
							parent := d.Nodes[n.Parent]
							plain := func(v gfc.Node) bool { return len(v.Layout) == 0 && len(v.Flags) == 0 && v.Style == "" }
							if parent.Kind == "VBox" && plain(parent) && plain(n) {
								stretch = 2
								s.set(out, "set_h_size_flags", 3)
								s.set(out, "set_v_size_flags", 4)
							}
						}
						s.set(out, "set_stretch_mode", stretch)

					}
				}
				for _, flag := range n.Layout {
					switch flag {
					case "LAYOUT_SIZE_HEXPANDING", "LAYOUT_SIZE_HPREFERREDEXPANDING", "LAYOUT_SIZE_HFIXEDEXPANDING":
						s.set(allocation, "set_h_size_flags", 3)
					case "LAYOUT_SIZE_VEXPANDING", "LAYOUT_SIZE_VPREFERREDEXPANDING":
						s.set(allocation, "set_v_size_flags", 3)
					case "LAYOUT_HCENTER":
						s.set(allocation, "set_h_size_flags", 4)
					case "LAYOUT_LEFT":
						s.set(allocation, "set_h_size_flags", 0)
					}
				}
				if expansion[i].Horizontal {
					s.set(allocation, "set_h_size_flags", 3)
				}
				if expansion[i].Vertical {
					s.set(allocation, "set_v_size_flags", 3)
				}
				if n.Tooltip != "" {
					result.staticTips.bindControlHelp(&s, out, d.WindowStyle, n.Tooltip)
				}
				if valueControl != nil {
					valueControl.node, valueControl.reportIndex = out, -1
					valueControl.key = gfc.PaintTarget{Owner: id, Index: i}
					valueControl.shown = valueControl.bounded(n.Value)
					if valueControl.dropdown {
						valueControl.shown = int32(s.integer(out, "get_selected"))
						valueControl.combo = s.mountTabCombo(out, n)
						if valueControl.combo != nil {
							valueControl.combo.present(&s, valueControl.shown)
						}
					}
					if n.Action.Function != "" {
						valueControl.reportIndex = len(result.tabControls)
					}
					if result.tabValues == nil {
						result.tabValues = make(map[gfc.PaintTarget]*tabValueControl)
					}
					result.tabValues[gfc.PaintTarget{Owner: id, Index: i}] = valueControl
				}
				if d.Native != nil && n.Bounds != nil {
					s.place(allocation, *n.Bounds)
				}
				if n.Action.Function != "" {
					result.tabControls = append(result.tabControls, tabControl{node: out, kind: n.Kind, name: n.Name, value: n.Value, spin: result.tabMount.spinners[gfc.PaintTarget{Owner: id, Index: i}]})
				}
				if s.err == nil && (n.NoMouseHit || n.NoFocusAcquisition) {
					result.tabEdits[gfc.PaintTarget{Owner: id, Index: i}].setInputPolicy(&s, true, n.NoFocusAcquisition)
				}
				if n.Disabled && n.Kind != "Spinner" {
					s.tabAvailability(out, n.Kind, true)
				}
				if d.Native != nil && n.WidgetAction != nil && !n.NoMouseHit {

					if result.hoverTargets == nil {
						result.hoverTargets = make(map[nodeRef]*gfc.Input)
					}
					result.hoverTargets[out] = &gfc.Input{Frame: frame, Dialog: id, Control: i}
					if n.Kind == "Label" || n.Kind == "Image" {

						s.set(out, "set_mouse_filter", 1)
					}
					if n.Disabled && n.Kind == "Button" {
						s.set(out, "set_mouse_behavior_recursive", 0)
					}
				}
				if valueControl != nil && valueControl.toggle != nil {
					s.err = errors.Join(s.err, valueControl.toggle.refreshCaption(&s))
				}
				if n.Kind == "Button" {
					s.err = errors.Join(s.err, result.tabMount.buttonCaptions[gfc.PaintTarget{Owner: id, Index: i}].refreshNow(&s))
				}
				if s.err == nil && n.Name != "" {
					switch n.Kind {
					case "Edit", "Button", "CheckBox", "RadioButton":
						s.listenTabNavigation(gfc.PaintTarget{Owner: id, Index: i}, out)
					}
				}
				s.listen(out, id, i, n.Kind, tabSignal)
				result.report.Widgets++
			}

			for i, n := range d.Nodes {
				if n.EmptyColumns <= 0 {
					continue
				}
				box := nodes[i]
				gap := s.integer(box, "get_theme_constant", "separation")
				tail := s.add(box, "Control")
				s.set(tail, "set_mouse_filter", 2)
				s.set(tail, "set_custom_minimum_size", vec2{float32(gap) * float32(n.EmptyColumns-1), 0})
			}
			if d.Tool != nil {

				for _, section := range d.Tool.Sections {
					form := slices.ContainsFunc(d.Nodes, func(n gfc.Node) bool { return n.Parent == section.Node })
					s.brushPage(nodes[section.Node], id, d.Tool.Style, section, form, &result.report, tabSignal)
				}
				s.bindTabPages(id, tabs, d, d.Tool.Active, tabSignal)
				if d.Width == 0 && d.Height == 0 && s.err == nil {
					for _, section := range d.Tool.Sections {
						skin := result.tabMount.skins[id]
						skin.content = append(skin.content, nodes[section.Node])
					}
				}
			} else if d.Native == nil {
				page := d.ActiveTab
				if key, ok := selectedTabs[id]; ok && frame.SameOwner(previous.frame) {
					old, _ := previous.frame.Dialog(id)
					if old.PageRevision == d.PageRevision {
						if i := slices.Index(tabKeys(d), key); i >= 0 {
							page = int32(i)
						}
					}
				}
				s.bindTabPages(id, tabs, d, page, tabSignal)
			}
		}
		if s.err == nil {
			s.err = result.tabMount.refreshSourceScrolls(&s, frame)
		}
		result.recordTabMount()
		if !s.checkNativeGuard() {
			for _, callbackErr := range []error{result.callbackError(), previous.callbackError()} {
				if callbackErr != nil && !errors.Is(s.err, callbackErr) {
					s.err = errors.Join(s.err, callbackErr)
				}
			}
			return previous, errors.Join(s.err, result.Close())
		}
	}
	var rootSwap *guiRootSwap
	active := frame.ActiveScreens()
	index := 0
	for _, source := range roots {
		outer := s.add(root, "Control")
		s.presentScreenRoot(outer, source)
		if source.Active && s.err == nil {
			if index >= len(active) || active[index].Handle() != source.Handle {
				s.err = errors.New("ordinary Screen metadata differs from active graph")
				break
			}
			s.drawScreen(outer, active[index], &result.report, result.signal, &result.help)
			index++
		}
	}
	forms := frame.Forms()
	var shared bool
	if len(forms) > 0 && s.err == nil {
		shared = existing != nil && frame.SameOwner(existing.frame) && samePopupForms(forms, existing.report.Forms)
		if !shared {
			focus = existing.focusedFormControl(&s)
			result.popup = s.createPopupLayer(frame, forms, existing)
		}
	}
	if result.popup != nil && existing != nil {
		was := existing.suppressSpinBlur
		existing.suppressSpinBlur = true
		defer func() { existing.suppressSpinBlur = was }()
	}

	if s.err == nil && keepTabs {
		s.err = result.applyRetainedTabPaint(previous)
	}
	if s.err == nil {
		var parent unsafe.Pointer
		var failure C.x5_win_error
		if C.x5_scene_parent(w.native, &parent, &failure) == 0 {
			s.err = errors.New(C.GoString(&failure.text[0]))
		} else {
			rootSwap = w.prepareGUIRoot(&s, result, previous, nodeRef(parent))
			if keepTabs {
				rootSwap.aboveHUD = previous.tabMount.aboveHUD
			}
			if s.err == nil {
				result.mountDrawFocus(&s, rootSwap)
			}
			if s.err != nil {
				return previous, errors.Join(s.err, result.Close())
			}
			mount := result.tabMount
			if keepTabs {
				mount = previous.tabMount
			}
			if mount != nil && !keepTabs {
				rootSwap.started = true
				w.noteGUIEffect()
				s.set(nodeRef(parent), "add_child", mount.ordinary)
			}
			rootSwap.commit(&s)
			if s.err == nil {
				s.guardDrawFocus()
			}
			if mount != nil && mount.aboveHUD != nil {
				if !keepTabs {
					s.set(w.guiRoot, "add_child", mount.aboveHUD)
				}
				s.set(w.guiRoot, "move_child", mount.aboveHUD, min(1, len(w.screenRoots)))
			}
			if mount != nil && mount.modal != nil {
				if keepTabs {
					s.set(nodeRef(parent), "move_child", mount.modal, -1)
				} else {
					s.set(nodeRef(parent), "add_child", mount.modal)
				}
			}
			if shared {
				s.err = errors.Join(s.err, existing.nativeError())
				s.set(nodeRef(parent), "move_child", existing.root, -1)
				s.err = errors.Join(s.err, existing.nativeError())
			} else if result.popup != nil {
				popupScene := s
				popupScene.tree = result.popup
				popupScene.set(nodeRef(parent), "add_child", result.popup.root)
				s.err = popupScene.err
			}
			result.baseTextures, result.baseWidgets = len(result.report.Textures), result.report.Widgets
			for _, h := range result.help {
				if s.err == nil {
					s.err = h.update(&s, h.area)
				}
			}
			result.reportHelp()
			if len(forms) == 0 && !hasModalTabs && !keepTabFocus {
				s.presentScreenFocus()
			}
			if result.popup != nil {
				popupScene := s
				popupScene.tree = result.popup
				if popupScene.checkNativeGuard() {
					result.popup.focusPresentedForm(&popupScene, focus, existing)
				}
				s.err = popupScene.err
				if s.err == nil {
					s.err = errors.Join(result.popup.observeResolutionChild(), result.popup.nativeError())
				}
			}
		}
	}
	if s.err == nil && len(result.transfers) > 0 {
		s.err = s.finishTransfers()
	}

	if s.err == nil && !keepTabs && result.tabMount != nil {
		s.err = s.refreshSurfaces(result.formSurfaces[:result.tabMount.surfaces])
	}
	if s.err == nil {
		s.err = s.mountProjectedPortraits()
	}
	if s.err == nil {
		s.err = result.refreshPrivateModels(&s)
	}
	if s.err == nil {
		s.err = result.refreshButtonVisuals(&s)
	}
	if s.err == nil {
		s.err = result.preflightStaticPage()
	}
	if shared {
		s.err = errors.Join(s.err, existing.nativeError())
	} else {
		s.err = errors.Join(s.err, result.popup.nativeError())
	}
	s.checkNativeGuard()
	if s.err == nil {
		s.err = result.commitSpatialTargets()
	}
	for _, callbackErr := range []error{result.callbackError(), previous.callbackError()} {
		if callbackErr != nil && !errors.Is(s.err, callbackErr) {
			s.err = errors.Join(s.err, callbackErr)
		}
	}
	if s.err != nil {
		if rootSwap != nil && rootSwap.started {
			w.guiFailure = fmt.Errorf("GFC root replacement stopped after native effects: %w", s.err)
			w.gui = nil
			return nil, errors.Join(w.guiFailure, result.Close(), previous.Close())
		}
		return previous, errors.Join(s.err, result.Close())
	}
	if keepTabs {
		result.commitRetainedTabs(previous)
	}
	if shared {
		result.popup = existing
		previous.popup = nil
	}
	if err := previous.Close(); err != nil {
		w.guiFailure = fmt.Errorf("GFC retirement stopped after native effects: %w", err)
		w.gui = nil
		return nil, errors.Join(w.guiFailure, result.Close())
	}
	w.scrollFrame, w.scrollPositions = frame, positions
	w.gui = result
	if empty {
		return nil, errors.Join(result.Close(), w.refreshCursor())
	}
	if p := w.staticScrollPress; p != nil && p.drag == nil {
		if _, err := w.staticScrollControl(); err != nil {
			return result, err
		}
	}
	return result, w.refreshCursor()
}

func (w *Window) Capture() (*image.NRGBA, error) {
	if e := w.check(); e != nil {
		return nil, e
	}
	var source *C.uchar
	var width, height C.int
	var f C.x5_win_error
	if C.x5_window_capture(w.native, &source, &width, &height, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(source))
	if width <= 0 || height <= 0 || int64(width) > math.MaxInt/4/int64(height) {
		return nil, errors.New("invalid native raster extent")
	}
	out := image.NewNRGBA(image.Rect(0, 0, int(width), int(height)))
	copy(out.Pix, unsafe.Slice((*byte)(unsafe.Pointer(source)), len(out.Pix)))
	return out, nil
}

func (w *Window) shaderParameterVector3(material nodeRef, name string) (vec3, error) {
	if err := w.check(); err != nil {
		return vec3{}, err
	}
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var value [3]C.float
	var failure C.x5_win_error
	if C.x5_scene_shader_vec3(w.native, unsafe.Pointer(material), key, C.size_t(len(name)), &value[0], &failure) == 0 {
		return vec3{}, fmt.Errorf("read shader parameter %s: %s", name, C.GoString(&failure.text[0]))
	}
	return vec3{float32(value[0]), float32(value[1]), float32(value[2])}, nil
}

func (s *scene) themeColor(node nodeRef, key string) (out [4]float32) {
	if s.err != nil {
		return
	}
	name := C.CString(key)
	defer C.free(unsafe.Pointer(name))
	var failure C.x5_win_error
	if C.x5_scene_theme_color(s.w.native, unsafe.Pointer(node), name, (*C.float)(unsafe.Pointer(&out[0])), &failure) == 0 {
		s.err = fmt.Errorf("get_theme_color(%s): %s", key, C.GoString(&failure.text[0]))
	}
	return
}
