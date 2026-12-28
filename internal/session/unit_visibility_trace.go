//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"os"
)

var traceUnitVisibility = os.Getenv("X5_TRACE_UNIT_VISIBILITY") == "1"

type unitVisibilityTrace struct {
	Serial        uint64
	Incarnation   uint32
	Frame         uint64
	InFrame       bool
	Milliseconds  uint32
	Before, After uint32
	Queries       map[string]any
	Error         string
}

func newUnitVisibilityTrace(h *services, binding *entityBinding) *unitVisibilityTrace {
	if !traceUnitVisibility {
		return nil
	}
	return &unitVisibilityTrace{
		Serial: binding.Serial, Incarnation: h.unitFrame.incarnation,
		Frame: h.unitFrame.ordinal, InFrame: h.unitFrame.activeFrame != nil,
		Milliseconds: GameMilliseconds(), Before: binding.unitFields.Flags,
		Queries: make(map[string]any),
	}
}
func (p *unitVisibilityTrace) boolean(name string, value bool) {
	if p != nil {
		p.Queries[name] = value
	}
}
func (p *unitVisibilityTrace) integer(name string, value int32) {
	if p != nil {
		p.Queries[name] = value
	}
}
func (p *unitVisibilityTrace) finish(binding *entityBinding, err error) {
	p.After = binding.unitFields.Flags

	if err == nil && !p.InFrame && (p.Before^p.After)&0x60 == 0 {
		return
	}
	if err != nil {
		p.Error = err.Error()
	}

	if line, marshalErr := json.Marshal(p); marshalErr == nil {
		fmt.Fprintf(os.Stderr, "Unit Parent visibility %s\n", line)
	}
}
