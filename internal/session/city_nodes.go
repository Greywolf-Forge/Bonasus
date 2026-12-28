//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_nodes.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type cityList struct{ storage unsafe.Pointer }

func (l *cityList) head() unsafe.Pointer {
	if l.storage == nil {
		return nil
	}
	return C.x5_city_list_head(l.storage)
}
func (l *cityList) len() int {
	if l.storage == nil {
		return 0
	}
	return int(C.x5_city_list_length(l.storage))
}
func (l *cityList) next(node unsafe.Pointer) unsafe.Pointer {
	return C.x5_city_list_next(l.storage, node)
}
func cityNodeID(node unsafe.Pointer) selectedObject {
	var owner, id C.int32_t
	C.x5_city_node_id(node, &owner, &id)
	return selectedObject{int32(owner), int32(id)}
}
func (l *cityList) find(key selectedObject) unsafe.Pointer {
	if l.storage == nil {
		return nil
	}
	return C.x5_city_list_find(l.storage, C.int32_t(key.owner), C.int32_t(key.id))
}
func (l *cityList) append(key selectedObject) error {
	store := l.storage
	if C.x5_city_list_append(&store, C.int32_t(key.owner), C.int32_t(key.id)) == 0 {
		l.storage = store
		return errors.New("unable to allocate SDK selected city node")
	}
	l.storage = store
	return nil
}
func (l *cityList) remove(node unsafe.Pointer) { C.x5_city_list_remove(l.storage, node) }

func (l *cityList) clear() { C.x5_city_list_clear(l.storage) }

func (l *cityList) close() {
	C.x5_city_list_delete(l.storage)
	l.storage = nil
}

//export x5_selected_city_node
func x5_selected_city_node(token C.uintptr_t, node unsafe.Pointer) unsafe.Pointer {
	h := mapOwner(token)
	if h == nil {
		return nil
	}
	if node == nil {
		return h.selectedCities.head()
	}
	return h.selectedCities.next(node)
}
