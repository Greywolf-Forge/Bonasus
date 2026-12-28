// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

func unitASCIIEqual(a, b string) (bool, error) {
	for _, text := range []string{a, b} {
		for index := range len(text) {
			if text[index] >= 0x80 || text[index] == 0 {
				return false, unsupportedCurrent("Unit name comparison requires its qualified ASCII strings")
			}
		}
	}
	if len(a) != len(b) {
		return false, nil
	}
	fold := func(c byte) byte {
		if c >= 'A' && c <= 'Z' {
			return c + ('a' - 'A')
		}
		return c
	}
	for index := range len(a) {
		if fold(a[index]) != fold(b[index]) {
			return false, nil
		}
	}
	return true, nil
}

func (s *CurrentTree) FindNamedAV(root int, name string) (int, error) {
	if s == nil || !s.valid(root) || name == "" {
		return -1, errors.New("model lookup requires a root and a name")
	}
	if _, err := unitASCIIEqual(name, name); err != nil {
		return -1, err
	}
	found := errors.New("found first scene object")
	result := -1
	err := s.walkUnitAV(root, func(id int, n *plotCurrentAV) error {
		if n.record == nil {
			return errors.New("scene object has no record")
		}
		if !n.namePresent {
			return nil
		}
		match, err := unitASCIIEqual(n.record.Name, name)
		if err != nil || !match {
			return err
		}
		result = id
		return found
	})
	if err == found {
		err = nil
	}
	return result, err
}

func (s *CurrentTree) FindUnitShadowAttachNode(root int, name string) (int, error) {
	id, err := s.FindNamedAV(root, name)
	if err != nil || id < 0 {
		return id, err
	}
	switch s.nodes[id].record.Type {
	case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiSwitchNode":
		return id, nil
	}
	return -1, nil
}

func (s *CurrentTree) SetUnitShadowScale(shadow int, art, global float32) error {
	if !finite32(art) || !finite32(global) {
		return errors.New("Unit shadow scale has a nonfinite source")
	}
	local, err := s.Local(shadow)
	if err != nil {
		return err
	}
	product := float32(pc24.Mul(float64(art), float64(global)))
	if !finite32(product) {
		return unsupportedCurrent("Unit shadow scale overflow")
	}
	local.Scale = math.Float32frombits(math.Float32bits(product) & 0x7fffffff)
	return s.SetLocal(shadow, local)
}

func (s *CurrentTree) SelectUnitFrozen(wrapper int, sequence uint16, requested bool, parentFlags uint32, runStarted, oldFrozen bool) (bool, error) {
	if wrapper == -1 {
		return oldFrozen, nil
	}
	if s == nil || !s.valid(wrapper) || s.nodes[wrapper].switchState == nil {
		return oldFrozen, errors.New("Unit freeze selection requires its actual wrapper")
	}
	n := s.nodes[wrapper]
	desired := requested && parentFlags&(0x80|0x800) == 0 && !runStarted
	if !oldFrozen && !desired {
		return oldFrozen, nil
	}
	selectOrdinary := func() (bool, error) {
		if len(n.children) == 0 {
			return false, nil
		}
		return false, s.Select(wrapper, 0)
	}
	if !desired {
		return selectOrdinary()
	}
	name := fmt.Sprintf("EC%04d", sequence)
	for slot, child := range n.children {
		if child < 0 {
			continue
		}
		if !s.valid(child) || s.nodes[child].record == nil {
			return oldFrozen, errors.New("Unit wrapper contains an invalid child")
		}
		object := s.nodes[child]
		if !object.namePresent {
			continue
		}
		match, err := unitASCIIEqual(object.record.Name, name)
		if err != nil {
			return oldFrozen, err
		}
		if match {
			if slot == 0 {
				return selectOrdinary()
			}
			return true, s.Select(wrapper, slot)
		}
	}
	return selectOrdinary()
}
