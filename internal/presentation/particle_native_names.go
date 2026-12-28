// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"strings"
)

func (m *particleModifierNameMap) copyNativeKeys(clones map[int32]int32) (*particleModifierNameMap, error) {
	if m == nil {
		return nil, errors.New("native particle System lacks its constructed name map")
	}
	out := new(particleModifierNameMap)
	for _, record := range m.list {
		cloned, ok := clones[record]
		if !ok {
			return nil, errors.New("native particle list lacks its typed child copy")
		}
		out.list = append(out.list, cloned)
	}
	if err := m.copyNativeKeysInto(out, clones); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *particleModifierNameMap) copyNativeKeysInto(out *particleModifierNameMap, clones map[int32]int32) error {
	if m == nil || out == nil {
		return errors.New("native key copy lacks physical System maps")
	}
	for _, bucket := range m.buckets {
		for _, entry := range bucket {
			cloned, ok := clones[entry.record]
			if !ok {
				return errors.New("native particle map reaches an absent clone-context value")
			}
			key := strings.Clone(entry.name)
			index := particleModifierNameBucket(key)
			entries := out.buckets[index]
			replaced := false
			for i := range entries {
				if entries[i].name == key {
					entries[i].record = cloned
					replaced = true
					break
				}
			}
			if !replaced {
				out.buckets[index] = append([]particleModifierNameEntry{{name: key, record: cloned}}, entries...)
				out.count++
			}
		}
	}
	return nil
}
