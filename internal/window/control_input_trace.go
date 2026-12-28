//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
)

var controlInputTraceEnabled = os.Getenv("X5_TRACE_GFC_INPUT") == "1"

func observeControlInput(boundary string, fields map[string]any) {
	if !controlInputTraceEnabled {
		return
	}
	fields["Owner"], fields["Boundary"], fields["TimeUnixNano"] = "Window.Go", boundary, time.Now().UnixNano()
	b, err := json.Marshal(fields)
	if err != nil {
		fmt.Fprintf(os.Stderr, "X5_GFC_INPUT encoding error: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "X5_GFC_INPUT %s\n", b)
}

func controlInputIdentity(in gfc.Input) map[string]any {
	owner, activation, allocation := in.HoverIdentity()
	fields := map[string]any{"Dialog": in.Dialog, "Control": in.Control,
		"FramePresent": in.Frame != nil, "Screen": in.IsScreen(),
		"IdentityOwner": owner, "Activation": activation, "Allocation": allocation,
		"Pointer": in.Pointer}
	if in.Frame != nil {
		fields["Revision"] = in.Frame.Revision()
		fields["Frame"] = fmt.Sprintf("%p", in.Frame)
	}
	return fields
}

func controlInputTree(t *DialogTree) map[string]any {
	current := t != nil && t.window != nil && t.current()
	fields := map[string]any{"Tree": fmt.Sprintf("%p", t), "Alive": t.alive(), "Current": current}
	if t != nil {
		fields["Root"] = fmt.Sprintf("%p", t.root)
		fields["Retired"] = t.retired
		if t.frame != nil {
			fields["Revision"] = t.frame.Revision()
		}
	}
	return fields
}

func controlInputPress(p *buttonTarget) any {
	if p == nil {
		return nil
	}
	return controlInputIdentity(p.input)
}

func controlInputBinding(t *DialogTree, node nodeRef) (map[string]any, bool) {
	fields := map[string]any{"Tree": controlInputTree(t), "LookedUp": false}
	if t == nil || t.window == nil || !t.current() {
		return fields, false
	}
	fields["LookedUp"] = true
	button, buttonOK := t.buttonTargets[node]
	fields["ButtonMatch"] = buttonOK
	if buttonOK {
		in := controlInputIdentity(button.input)
		in["FrameSameOwner"] = button.input.Frame != nil && t.frame != nil && button.input.Frame.SameOwner(t.frame)
		fields["Button"] = in
	}
	hover := t.hoverTargets[node]
	fields["HoverMatch"] = hover != nil
	if hover != nil {
		in := controlInputIdentity(*hover)
		in["FrameSameOwner"] = hover.Frame != nil && t.frame != nil && hover.Frame.SameOwner(t.frame)
		fields["Hover"] = in
	}
	return fields, buttonOK
}

func (w *Window) controlInputScalar(node nodeRef, method string, args ...any) map[string]any {
	s := scene{w: w}
	v := s.integer(node, method, args...)
	if s.err != nil {
		return map[string]any{"Known": false, "Error": s.err.Error()}
	}
	return map[string]any{"Known": true, "Value": v}
}

func (w *Window) observeGlobalControlInput(relay nodeRef, op int, x, y float32) {
	if !controlInputTraceEnabled {
		return
	}
	var popup *DialogTree
	if w.gui != nil {
		popup = w.gui.popup
	}
	fields := map[string]any{
		"Phase":       "global-node-input-before-gui",
		"NativeRelay": fmt.Sprintf("%p", relay), "Op": op, "Pressed": op == globalLeftDown,
		"Tree": controlInputTree(w.gui), "PopupTree": controlInputTree(popup),
		"Press":                 controlInputPress(w.buttonPointer.pressed),
		"HeldButtonCachedOver":  fmt.Sprintf("%p", w.buttonPointer.over),
		"PendingRelease":        w.pendingRelease != nil,
		"ViewportHandled":       "UNKNOWN",
		"EventCoordinatesKnown": true, "X": x, "Y": y,
	}
	var active C.int
	var failure C.x5_win_error
	if C.x5_button_window_focus(w.native, unsafe.Pointer(relay), &active, &failure) == 0 {
		fields["WindowFocus"] = map[string]any{"Known": false, "Error": C.GoString(&failure.text[0])}
	} else {
		fields["WindowFocus"] = map[string]any{"Known": true, "Value": active != 0}
	}

	var freshHover nodeRef
	var freshHoverKnown bool
	var object unsafe.Pointer
	failure = C.x5_win_error{}
	if C.x5_hover_control(w.native, unsafe.Pointer(relay), &object, &failure) == 0 {
		fields["FreshNativeHover"] = map[string]any{"Known": false, "Error": C.GoString(&failure.text[0])}
	} else {
		hit := nodeRef(object)
		freshHover, freshHoverKnown = hit, true
		fields["FreshNativeHover"] = w.controlInputNode(hit)
		if hit != nil {
			mainBinding, _ := controlInputBinding(w.gui, hit)
			popupBinding, _ := controlInputBinding(popup, hit)
			fields["MainBinding"], fields["PopupBinding"] = mainBinding, popupBinding
		}
	}

	s := scene{w: w}
	focus := s.focusOwner(relay)
	if s.err != nil {
		fields["GUIKeyboardFocus"] = map[string]any{"Known": false, "Error": s.err.Error()}
	} else {
		f := map[string]any{"Known": true, "Present": focus != nil, "Object": fmt.Sprintf("%p", focus)}
		if focus != nil {
			f["InstanceID"] = w.controlInputScalar(focus, "get_instance_id")
		}
		fields["GUIKeyboardFocus"] = f
	}
	if w.buttonPointer.pressed == nil {
		fields["MainActionText"] = w.controlInputActionText(w.gui, freshHover, freshHoverKnown)
		fields["PopupActionText"] = w.controlInputActionText(popup, freshHover, freshHoverKnown)
	}
	observeControlInput("global-current-hit", fields)
}

func (w *Window) controlInputNode(node nodeRef) map[string]any {
	fields := map[string]any{"Known": true, "Present": node != nil, "Object": fmt.Sprintf("%p", node),
		"ClassName": "UNKNOWN", "NodeName": "UNKNOWN"}
	if node == nil {
		return fields
	}
	idScene := scene{w: w}
	id := uint64(idScene.integer(node, "get_instance_id"))
	if idScene.err != nil {
		fields["InstanceID"] = map[string]any{"Known": false, "Error": idScene.err.Error()}
		fields["DependentGetters"] = "NOT_OBSERVED_WITHOUT_INSTANCE_ID"
		return fields
	}
	fields["InstanceID"] = map[string]any{"Known": true, "Value": id}
	objectScene := scene{w: w}
	current := objectScene.objectByID(id)
	if objectScene.err != nil {
		fields["ObjectDB"] = map[string]any{"Known": false, "Error": objectScene.err.Error()}
		fields["DependentGetters"] = "NOT_OBSERVED_WITHOUT_LIVE_OBJECT"
		return fields
	}
	fields["ObjectDB"] = map[string]any{"Known": true, "Present": current != nil,
		"Object": fmt.Sprintf("%p", current), "SameObject": current == node}
	if current == nil || current != node {
		fields["DependentGetters"] = "NOT_OBSERVED_WITHOUT_SAME_LIVE_OBJECT"
		return fields
	}
	classes := make(map[string]any, 4)
	for _, name := range []string{"Button", "MarginContainer", "TextureRect", "Control"} {
		classes[name] = w.controlInputScalar(node, "is_class", name)
	}
	fields["ClassMatches"] = classes
	buttonClass := classes["Button"].(map[string]any)
	if buttonClass["Known"] == true && buttonClass["Value"] == 1 {
		fields["Disabled"] = w.controlInputScalar(node, "is_disabled")
	} else {
		fields["Disabled"] = map[string]any{"Known": false, "Reason": "NOT_OBSERVED_WITHOUT_BUTTON_CLASS"}
	}
	fields["MouseFilter"] = w.controlInputScalar(node, "get_mouse_filter")
	fields["VisibleInTree"] = w.controlInputScalar(node, "is_visible_in_tree")
	rectScene := scene{w: w}
	rect := rectScene.observedRect(node)
	if rectScene.err != nil {
		fields["GlobalRect"] = map[string]any{"Known": false, "Error": rectScene.err.Error()}
	} else {
		fields["GlobalRect"] = map[string]any{"Known": true, "Value": rect}
	}
	parentScene := scene{w: w}
	parent := parentScene.nodeParent(node)
	if parentScene.err != nil {
		fields["Parent"] = map[string]any{"Known": false, "Error": parentScene.err.Error()}
	} else {
		p := map[string]any{"Known": true, "Present": parent != nil, "Object": fmt.Sprintf("%p", parent)}
		if parent != nil {
			p["InstanceID"] = w.controlInputScalar(parent, "get_instance_id")
		}
		fields["Parent"] = p
	}
	return fields
}

func (w *Window) controlInputActionText(t *DialogTree, hover nodeRef, hoverKnown bool) map[string]any {
	fields := map[string]any{"Tree": controlInputTree(t), "Inspected": false}
	if t == nil || t.window != w || !t.current() {
		return fields
	}
	fields["Inspected"] = true
	fields["ActionTextCount"] = len(t.actionText)
	fields["ButtonTargetCount"] = len(t.buttonTargets)
	fields["HoverTargetCount"] = len(t.hoverTargets)
	keys := make([]gfc.PaintTarget, 0, len(t.actionText))
	for key := range t.actionText {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Owner != keys[j].Owner {
			return keys[i].Owner < keys[j].Owner
		}
		return keys[i].Index < keys[j].Index
	})
	entries := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		leaf := t.actionText[key]
		binding, _ := controlInputBinding(t, leaf.button)
		entry := map[string]any{"KeyOwner": key.Owner, "KeyIndex": key.Index,
			"Button": w.controlInputNode(leaf.button), "Stack": w.controlInputNode(leaf.stack),
			"Binding": binding, "FreshHoverKnown": hoverKnown}
		if hoverKnown {
			entry["ButtonIsFreshHover"] = leaf.button != nil && leaf.button == hover
			entry["StackIsFreshHover"] = leaf.stack != nil && leaf.stack == hover
		}
		entries = append(entries, entry)
	}
	fields["Entries"] = entries
	return fields
}
