// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

func (s *CurrentTree) retireCurrentSubtree(root int, retained []int, retireRuntime func(CurrentRuntime) error) error {
	if s == nil || !s.valid(root) || s.nodes[root].parent >= 0 {
		return errors.New("selected CURRENT retirement lacks its detached physical root")
	}
	owned := make(map[int]bool)
	var origins []*CurrentImport
	var admit func(int) error
	admit = func(id int) error {
		if !s.valid(id) || owned[id] {
			return errors.New("selected CURRENT retirement has an invalid/cyclic child")
		}
		n := s.nodes[id]
		if slices.Contains(retained, id) {
			owned[id] = true
			return nil
		}
		if n.effectSnapshot {
			return unsupportedCurrent("snapshot cannot retire live CURRENT AVs")
		}
		if n.origin != nil {
			if n.origin.actor != nil || n.origin.managed != nil || slices.Index(s.imports, n.origin) < 0 {
				return unsupportedCurrent("selected CURRENT retirement needs its actual unmanaged import owner")
			}
			if !slices.Contains(origins, n.origin) {
				origins = append(origins, n.origin)
			}
		}
		owned[id] = true
		for _, child := range n.children {
			if child >= 0 {
				if !s.valid(child) || s.nodes[child].parent != id {
					return errors.New("selected CURRENT retirement child has another parent")
				}
				if err := admit(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := admit(root); err != nil {
		return err
	}
	for id, n := range s.nodes {
		if n == nil || owned[id] {
			continue
		}
		for _, child := range n.children {
			if owned[child] {
				return errors.New("selected CURRENT retirement has an external parent")
			}
		}
	}
	var release func(int) error
	release = func(id int) error {
		if slices.Contains(retained, id) {
			return nil
		}
		return s.retireCurrentAV(id, release)
	}
	if err := release(root); err != nil {
		return err
	}
	if !s.valid(root) && s.root == root {
		s.root = -1
	}

	for _, origin := range origins {
		if !s.valid(origin.root) {
			origin.root = -1
		}
		live := false
		for _, n := range s.nodes {
			if n != nil && n.origin == origin {
				live = true
				break
			}
		}
		if live {
			continue
		}
		if origin.runtime != nil {
			if retireRuntime == nil {
				return unsupportedCurrent("retired selected CURRENT namespace lacks its typed runtime release")
			}
			if err := retireRuntime(origin.runtime); err != nil {
				return err
			}
		}
		at := slices.Index(s.imports, origin)
		if at < 0 {
			return errors.New("selected CURRENT namespace lost its actual owner")
		}
		s.imports = slices.Delete(s.imports, at, at+1)
		*origin = CurrentImport{tree: s, root: -1}
	}
	return nil
}
