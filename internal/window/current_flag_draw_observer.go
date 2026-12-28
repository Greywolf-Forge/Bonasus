//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
)

type currentFlagDrawObserver func(currentFlagDrawEvent)

type currentFlagDrawEvent struct {
	Stage           string
	Occurrence      nap.CurrentDrawObject
	OccurrenceKnown bool
	Fields          map[string]any
	Error           error
}

func currentFlagRowObserver(observe currentFlagDrawObserver, pass *currentUnitDrawPass, item nap.CurrentDrawObject, index int, receiver string) currentFlagDrawObserver {
	if observe == nil {
		return nil
	}
	return func(event currentFlagDrawEvent) {
		if observe != nil {
			event.Occurrence, event.OccurrenceKnown = item, true
			if event.Fields == nil {
				event.Fields = make(map[string]any)
			}
			event.Fields["Receiver"], event.Fields["RowIndex"] = receiver, index
			event.Fields["PrefixReached"] = pass.reached
			event.Fields["PrefixShapes"] = pass.report.Shapes
			event.Fields["PrefixTriangles"] = pass.report.Triangles
			observe(event)
		}
	}
}

func currentFlagErrorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func currentFlagObserveRowResult(observe currentFlagDrawObserver, part *spatialPart, partKnown bool, drawErr, hideErr, returnedErr error) {
	if observe != nil {
		_, directUnsupported := drawErr.(*nap.UnsupportedCurrent)
		fields := map[string]any{
			"DrawError":         currentFlagErrorText(drawErr),
			"HideError":         currentFlagErrorText(hideErr),
			"ReturnedError":     currentFlagErrorText(returnedErr),
			"DirectUnsupported": directUnsupported,
			"PartKnown":         partKnown,
		}
		if partKnown {
			fields["PartPresent"] = part != nil
			fields["NodePresent"] = part != nil && part.node != nil
			fields["Visible"] = part != nil && part.visible
		}
		observe(currentFlagDrawEvent{Stage: "row-result", Fields: fields, Error: drawErr})
	}
}

func currentFlagObserveLease(observe currentFlagDrawObserver, mode string, program *currentUnitProgram, err error) {
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "program-lease", Fields: map[string]any{
			"Mode": mode, "ProgramID": fmt.Sprintf("%p", program),
			"Ready":         program != nil && program.ready.Load(),
			"NativePresent": program != nil && program.native != nil,
		}, Error: err})
	}
}

type currentFlagHardwareQuery func(func() (nap.SkinRendererCapabilities, error), nap.SkinShaderReceiver) (bool, error)

func currentFlagHardwareObserved(program *currentUnitProgram, query currentFlagHardwareQuery, observe currentFlagDrawObserver) (bool, error) {
	if observe == nil {
		return query(program.pool.currentSkinCapabilities, program)
	}
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "hardware-begin", Fields: map[string]any{"DataScope": "predicate-internal"}})
	}
	capabilitiesReached := false
	capabilities := func() (nap.SkinRendererCapabilities, error) {
		value, err := program.pool.currentSkinCapabilities()
		capabilitiesReached = true
		if observe != nil {
			observe(currentFlagDrawEvent{Stage: "capabilities", Fields: map[string]any{"Capabilities": value}, Error: err})
		}
		return value, err
	}
	receiver := currentFlagObservedSkinReceiver{actual: program, observe: observe}
	hardware, err := query(capabilities, &receiver)
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "hardware-result", Fields: map[string]any{
			"Hardware": hardware, "CapabilitiesReached": capabilitiesReached,
			"DeclarationCalls": receiver.declarationCalls,
		}, Error: err})
	}
	return hardware, err
}

type currentFlagObservedSkinReceiver struct {
	actual           nap.SkinShaderReceiver
	observe          currentFlagDrawObserver
	declarationCalls int
}

func (r *currentFlagObservedSkinReceiver) AllPassesHaveVertexShader() (bool, error) {
	value, err := r.actual.AllPassesHaveVertexShader()
	if r.observe != nil {
		r.observe(currentFlagDrawEvent{Stage: "all-passes-vertex-shader", Fields: map[string]any{"Value": value}, Error: err})
	}
	return value, err
}

func (r *currentFlagObservedSkinReceiver) VertexDeclaration() (nap.SkinVertexDeclarationReceiver, error) {
	declaration, err := r.actual.VertexDeclaration()
	r.declarationCalls++
	if r.observe != nil {
		r.observe(currentFlagDrawEvent{Stage: "vertex-declaration", Fields: map[string]any{
			"Call": r.declarationCalls, "Present": declaration != nil,
		}, Error: err})
	}
	if err != nil || declaration == nil {
		return declaration, err
	}
	return currentFlagObservedDeclaration{actual: declaration, observe: r.observe}, nil
}

type currentFlagObservedDeclaration struct {
	actual  nap.SkinVertexDeclarationReceiver
	observe currentFlagDrawObserver
}

func (d currentFlagObservedDeclaration) SoftwareVertexProcessingRequested() (bool, error) {
	value, err := d.actual.SoftwareVertexProcessingRequested()
	if d.observe != nil {
		d.observe(currentFlagDrawEvent{Stage: "software-vertex-processing", Fields: map[string]any{"Value": value}, Error: err})
	}
	return value, err
}
