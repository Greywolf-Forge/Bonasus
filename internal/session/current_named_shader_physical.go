// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/nap"
)

func (b *currentNamedShaderInputs) walkPhysical(root, scope nap.CurrentAVReference) error {
	if b == nil || b.retired || root.IsNull() || scope.IsNull() {
		return errors.New("named shader walk requires a live bank and physical scope")
	}
	visiting := make(map[nap.CurrentAVReference]bool)
	var visit func(nap.CurrentAVReference) error
	visit = func(ref nap.CurrentAVReference) error {
		if visiting[ref] {
			return &nap.UnsupportedCurrent{Operation: "named shader walk reached an AV cycle"}
		}
		tree, object, err := ref.Resolve()
		if err != nil {
			return err
		}
		visiting[ref] = true
		defer delete(visiting, ref)
		for slot := 0; ; slot++ {
			count, err := tree.ExtraDataSlotCount(object)
			if err != nil {
				return err
			}
			if slot >= count {
				break
			}
			extra, err := tree.ExtraDataSlot(object, slot)
			if err != nil {
				return err
			}
			if extra == nil || extra.Type() != "NiStringExtraData" {
				continue
			}
			value, present, err := extra.PhysicalString()
			if err != nil {
				return err
			}
			if !present {
				value = ""
			}
			if err := b.registerPhysicalString(scope, ref, value); err != nil {
				return err
			}
		}
		if !tree.IsNode(object) {
			return nil
		}
		for slot := 0; ; slot++ {
			count, err := tree.ChildSlotCount(object)
			if err != nil {
				return err
			}
			if slot >= count {
				break
			}
			child, err := tree.Child(object, slot)
			if err != nil {
				return err
			}
			if child < 0 {
				continue
			}
			childRef, err := tree.AVReference(child)
			if err != nil {
				return err
			}
			if err := visit(childRef); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(root)
}

type currentNamedShaderStringError struct {
	Node, Scope             nap.CurrentAVReference
	Name, Getter, Remaining string
	Cause                   error
}

func (e *currentNamedShaderStringError) Error() string {
	return fmt.Sprintf("physical GSC %q=%q: %v", e.Name, e.Getter, e.Cause)
}
func (e *currentNamedShaderStringError) Unwrap() error { return e.Cause }

func (b *currentNamedShaderInputs) registerPhysicalString(scope, node nap.CurrentAVReference, value string) error {
	if end := strings.IndexByte(value, 0); end >= 0 {
		value = value[:end]
	}
	if len(value) > math.MaxInt32 {
		return &nap.UnsupportedCurrent{Operation: "GSC CString exceeds its signed source length"}
	}
	rest := currentGSCNormalize(value)
	for currentGSCPrefix(rest) {
		rest = rest[4:]
		eq, lf := strings.IndexByte(rest, '='), strings.IndexByte(rest, '\n')
		name := currentGSCMid(rest, 0, eq)
		var getter string
		if lf > 0 {
			getter = currentGSCMid(rest, eq+1, lf-eq-2)
		} else {
			getter = currentGSCMid(rest, eq+1, len(rest)-(eq+1))
		}
		getter = currentGSCNormalize(getter)
		name = currentGSCNormalize(name)
		if lf > 0 {
			rest = rest[lf+1:]
		} else {
			rest = ""
		}
		rest = currentGSCTrimRest(rest)
		mode := currentGSCMode(getter)
		selected, err := node.CurrentNamedShaderSource(mode)
		if err == nil && !selected.IsNull() {
			err = b.registerAVCallback(scope, name, selected, mode)
		}
		if err != nil {
			return &currentNamedShaderStringError{Node: node, Scope: scope, Name: name, Getter: getter, Remaining: rest, Cause: err}
		}
	}
	return nil
}

func currentGSCPrefix(value string) bool {
	if len(value) < 4 || value[3] != ':' {
		return false
	}
	return (value[0] == 'G' || value[0] == 'g') && (value[1] == 'S' || value[1] == 's') && (value[2] == 'C' || value[2] == 'c')
}

func currentGSCMid(value string, start, count int) string {
	if start < 0 {
		start = 0
	}
	if count < 0 {
		count = 0
	}
	if start+count > len(value) {
		count = len(value) - start
	}
	if start > len(value) {
		return ""
	}
	return value[start : start+count]
}

func currentGSCNormalize(value string) string {
	value = strings.ReplaceAll(value, "\t", " ")
	value = strings.Trim(value, " ")

	for i := strings.LastIndexByte(value, ' '); i >= 0; {
		j := i - 1
		for j >= 0 && value[j] == ' ' {
			j--
		}
		value = value[:j+1] + value[i:]
		if j <= 0 {
			break
		}
		i = strings.LastIndexByte(value[:j-1], ' ')
	}
	return value
}

func currentGSCTrimRest(value string) string {
	space := func(b byte) bool { return b == 9 || b == 10 || b == 11 || b == 12 || b == 13 || b == 32 || b == 160 }
	start, end := 0, len(value)
	for start < end && space(value[start]) {
		start++
	}
	for end > start && space(value[end-1]) {
		end--
	}
	return value[start:end]
}

func currentGSCMode(getter string) uint32 {
	switch getter {
	case "wpos", "position":
		return 1
	case "lpos":
		return 2
	case "ambient":
		return 4
	case "ambient_nm":
		return 5
	case "diffuse":
		return 6
	case "diffuse_nm":
		return 7
	case "specular":
		return 8
	case "specular_nm":
		return 9
	}
	return 0
}
