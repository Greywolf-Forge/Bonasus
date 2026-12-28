// SPDX-License-Identifier: MIT
package nap

type CurrentNativeRuntimeCopyBinding interface {
	BindNativeCopy(*CurrentImport) error
}

type CurrentNativeOwnedAVProvider interface {
	NativeOwnedAVs(ownerOccurrence int) ([]int, error)
}

func (i *CurrentImport) nativeOwnedAVs(object int) ([]int, error) {
	provider, ok := i.runtime.(CurrentNativeOwnedAVProvider)
	if !ok {
		return nil, nil
	}
	if !i.tree.valid(object) || i.tree.nodes[object].origin != i {
		return nil, unsupportedCurrent("native owned AV source is outside its import")
	}
	occurrences, err := provider.NativeOwnedAVs(i.tree.nodes[object].occurrence)
	if err != nil {
		return nil, err
	}
	objects := make([]int, len(occurrences))
	for index, occurrence := range occurrences {
		objects[index], err = i.Object(occurrence)
		if err != nil {
			return nil, err
		}
	}
	return objects, nil
}

func (i *CurrentImport) ObjectOccurrence(object int) (int, error) {
	if i == nil || i.tree == nil || !i.tree.valid(object) || i.tree.nodes[object].origin != i {
		return -1, unsupportedCurrent("current AV belongs to another import")
	}
	return i.tree.nodes[object].occurrence, nil
}

func (i *CurrentImport) NativeRuntimeCloneOrder() (copyOrder, processOrder []int, err error) {
	if i == nil || i.tree == nil || !i.tree.valid(i.root) {
		return nil, nil, unsupportedCurrent("native runtime order lacks its import root")
	}
	var walk func(int, *[]int, map[int]bool) error
	walk = func(id int, result *[]int, visited map[int]bool) error {
		if !i.tree.valid(id) || visited[id] {
			return unsupportedCurrent("native runtime order reaches a repeated or invalid AV")
		}
		visited[id] = true
		n := i.tree.nodes[id]
		if n.origin != i {
			return unsupportedCurrent("native runtime order reaches a foreign import")
		}
		*result = append(*result, n.occurrence)
		for slot := range n.children {
			if child := n.children[slot]; child >= 0 {
				if err := walk(child, result, visited); err != nil {
					return err
				}
			}
		}
		owned, err := i.nativeOwnedAVs(id)
		if err != nil {
			return err
		}
		for _, child := range owned {
			if err := walk(child, result, visited); err != nil {
				return err
			}
		}
		return nil
	}
	if err = walk(i.root, &copyOrder, make(map[int]bool)); err != nil {
		return nil, nil, err
	}
	if err = walk(i.root, &processOrder, make(map[int]bool)); err != nil {
		return nil, nil, err
	}
	return
}
