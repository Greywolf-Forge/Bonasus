//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"time"
)

var worldLoadTraceEnabled = os.Getenv("X5_TRACE_WORLD_LOAD") == "1"

func observeWorldLoad(owner, event string, fields map[string]any) {
	if !worldLoadTraceEnabled {
		return
	}
	fields["Owner"], fields["Event"], fields["TimeUnixNano"] = owner, event, time.Now().UnixNano()
	data, err := json.Marshal(fields)
	if err != nil {
		fmt.Fprintf(os.Stderr, "X5_WORLD_LOAD encoding error: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "X5_WORLD_LOAD %s\n", data)
}

const fileEdgeObserver = `
signal file_edge(record: String)
signal file_activation(record: String)
var trace_files: Tree

func trace_file_tree(tree: Tree) -> int:
 trace_files = tree
 var status := tree.gui_input.connect(trace_file_edge.bind(true))
 if status != OK:
  return status
 return tree.item_activated.connect(trace_file_activation)

func trace_file_activation() -> void:
 file_activation.emit(JSON.stringify({
  "Boundary": "files.item_activated", "TreeID": trace_id(trace_files),
  "SelectedID": trace_id(trace_files.get_selected())
 }))

func trace_id(obj: Object) -> int:
 return obj.get_instance_id() if is_instance_valid(obj) else 0

func trace_file_edge(event: InputEvent, from_tree: bool) -> void:
 if not event is InputEventMouseButton or event.button_index != MOUSE_BUTTON_LEFT:
  return
 var local: Vector2 = event.position
 var viewport_point: Vector2 = event.position
 var hit: TreeItem
 var selected: TreeItem
 if is_instance_valid(trace_files):
  var transform := trace_files.get_global_transform_with_canvas()
  if from_tree:
   viewport_point = transform * local
  else:
   local = transform.affine_inverse() * viewport_point
  hit = trace_files.get_item_at_position(local)
  selected = trace_files.get_selected()
 var vp := get_viewport()
 file_edge.emit(JSON.stringify({
  "Boundary": "files.gui_input" if from_tree else "modal._input",
  "Pressed": event.pressed, "DoubleClick": event.double_click,
  "ViewportXY": [viewport_point.x,viewport_point.y], "TreeLocalXY": [local.x,local.y],
  "TreeID": trace_id(trace_files), "HitID": trace_id(hit), "SelectedID": trace_id(selected),
  "HoveredID": trace_id(vp.gui_get_hovered_control()), "FocusID": trace_id(vp.gui_get_focus_owner())
 }))
`

func (m *fileModal) traceFileSignal(event, record string) {
	fields := map[string]any{"Mode": m.prompt.Mode, "Directory": m.list.Directory}
	if json.Valid([]byte(record)) {
		fields["Native"] = json.RawMessage(record)
	} else {
		fields["ObservationError"] = "invalid native signal record"
	}
	if t := m.tables; t != nil && len(t.fileItems) > 0 {
		first := t.fileItems[0]
		s := scene{w: m.w}
		fields["FirstItemID"] = s.integer(first, "get_instance_id")
		fields["FirstName"] = t.items[first]
		if s.err != nil {
			fields["ItemIDError"] = s.err.Error()
		}
	}
	observeWorldLoad("Window", event, fields)
}

type fileReadinessTrace struct {
	ModalID, TreeID, ConfirmID, SelectedID int
	Mode                                   int
	Directory, CurrentName, SelectedName   string
	ConfirmEnabled                         bool
	ConfirmBounds                          [4]float32
	ActionPending                          bool
	ObservationError                       string
}

func (m *fileModal) traceFileReadiness() {
	q := fileReadinessTrace{
		Mode: int(m.prompt.Mode), Directory: m.list.Directory,
		CurrentName: m.selected, ActionPending: m.action != nil,
	}
	var observationErr error
	if m.root == nil || m.confirm == nil || m.tables == nil || m.tables.body == nil || m.tables.files == nil {
		observationErr = errors.New("FileChooser readiness has no live modal/table/confirm owner")
	} else {
		s := scene{w: m.w}
		q.ModalID = s.integer(m.root, "get_instance_id")
		q.TreeID = s.integer(m.tables.files, "get_instance_id")
		q.ConfirmID = s.integer(m.confirm, "get_instance_id")
		disabled := s.integer(m.confirm, "is_disabled")
		q.ConfirmEnabled = s.err == nil && disabled == 0
		q.ConfirmBounds = s.observedRect(m.confirm)
		if s.err == nil {
			_, selected, err := s.fileTreeRow(m.tables.files)
			observationErr = err
			if err == nil && selected {
				item := s.borrowedNode(m.tables.files, "get_selected")
				if s.err == nil {
					q.SelectedID = s.integer(item, "get_instance_id")
					var owned bool
					q.SelectedName, owned = m.tables.items[item]
					if !owned || q.SelectedID == 0 {
						observationErr = errors.New("selected file item is not owned by this table")
					}
				}
			}
		}
		observationErr = errors.Join(observationErr, s.err)
		if q.ModalID == 0 || q.TreeID == 0 || q.ConfirmID == 0 {
			observationErr = errors.Join(observationErr, errors.New("FileChooser readiness has a zero native owner identity"))
		}
	}
	for _, v := range q.ConfirmBounds {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			q.ConfirmBounds = [4]float32{}
			observationErr = errors.Join(observationErr, errors.New("FileChooser confirm bounds are not finite"))
			break
		}
	}
	if observationErr != nil {
		q.ObservationError = observationErr.Error()
		q.ConfirmEnabled = false
	}
	if m.readinessTraceSeen && q == m.readinessTrace {
		return
	}
	m.readinessTrace, m.readinessTraceSeen = q, true
	observeWorldLoad("Window", "file-confirm-readiness", map[string]any{
		"Boundary": "post-selection-poll-before-action",
		"ModalID":  q.ModalID, "TreeID": q.TreeID, "ConfirmID": q.ConfirmID,
		"SelectedID": q.SelectedID, "Mode": q.Mode, "Directory": q.Directory,
		"CurrentName": q.CurrentName, "SelectedName": q.SelectedName,
		"ConfirmEnabled": q.ConfirmEnabled, "ConfirmBounds": q.ConfirmBounds,
		"ActionPending": q.ActionPending, "ObservationError": q.ObservationError,
	})
}
