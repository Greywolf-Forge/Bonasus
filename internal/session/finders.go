//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "finders.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/pathing"
)

//export x5_go_flood
func x5_go_flood(token C.uintptr_t, context unsafe.Pointer, width, height, sx, sy, wx, wy, cardinal C.int) C.int {
	h := mapOwner(token)
	if h == nil || context == nil {
		return 0
	}
	var mask C.uint8_t
	var failure C.x5_failure
	_, err := pathing.Flood(int(width), int(height), int(sx), int(sy), wx != 0, wy != 0, cardinal != 0,
		func(parent, current int, candidates []int32) (uint8, error) {
			mask = 0
			if C.x5_flood_step(context, C.int(parent), C.int(current), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(candidates))), C.int(len(candidates)), &mask, &failure) == 0 {
				return 0, errors.New(C.GoString(&failure.text[0]))
			}
			return uint8(mask), nil
		})
	if err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

type finderState struct {
	paths map[unsafe.Pointer]*pathing.Ordered
}

type finderResult struct {
	value   C.int
	failure C.x5_failure
}

type sdkPath struct {
	context unsafe.Pointer
	goal    int
	out     finderResult
}

func (v *sdkPath) call(op, parent, node, change, g, h int) (int, error) {
	if C.x5_path_call(v.context, C.int(op), C.int(parent), C.int(node), C.int(change), C.int(g), C.int(h), &v.out.value, &v.out.failure) == 0 {
		return 0, errors.New(C.GoString(&v.out.failure.text[0]))
	}
	return int(v.out.value), nil
}
func (v *sdkPath) Destination() (bool, error) {
	value, err := v.call(C.X5_PATH_DEST, -1, v.goal, 0, 0, 0)
	return value != 0, err
}
func (v *sdkPath) Estimate(node int) (int, error) {
	return v.call(C.X5_PATH_ESTIMATE, -1, node, 0, 0, 0)
}
func (v *sdkPath) Edge(parent, node int, validate bool) (int, error) {
	op := C.X5_PATH_PROPAGATE
	if validate {
		op = C.X5_PATH_EDGE
	}
	return v.call(op, parent, node, 0, 0, 0)
}
func (v *sdkPath) Link(parent, node int, reason pathing.Change, g, h int) error {
	_, e := v.call(C.X5_PATH_LINK, parent, node, int(reason), g, h)
	return e
}
func (v *sdkPath) Close(node int) error { _, e := v.call(C.X5_PATH_CLOSE, -1, node, 0, 0, 0); return e }

//export x5_go_ordered
func x5_go_ordered(token C.uintptr_t, ctx unsafe.Pointer, width, height, start, goal, wx, wy, cardinal, keep C.int) C.int {
	h := mapOwner(token)
	if h == nil || ctx == nil {
		return -1
	}
	if h.paths == nil {
		h.paths = make(map[unsafe.Pointer]*pathing.Ordered)
	}
	tree := h.paths[ctx]
	if tree == nil {
		tree = &pathing.Ordered{}
		h.paths[ctx] = tree
		keep = 0
	}
	found, err := tree.Search(int(width), int(height), int(start), int(goal), wx != 0, wy != 0, cardinal != 0, keep != 0, &sdkPath{context: ctx, goal: int(goal)})
	if err != nil {
		h.fail(err)
		return -1
	}
	if found {
		return 1
	}
	return 0
}

//export x5_go_path_release
func x5_go_path_release(token C.uintptr_t, ctx unsafe.Pointer) {
	h := cgo.Handle(token).Value().(*services)
	delete(h.paths, ctx)
}

type sdkLists struct {
	ctx unsafe.Pointer
	out finderResult
}

func (s *sdkLists) call(op, parent, node, previous, next, depth int) (bool, error) {
	if C.x5_list_call(s.ctx, C.int(op), C.int(parent), C.int(node), C.int(previous), C.int(next), C.int(depth), &s.out.value, &s.out.failure) == 0 {
		return false, errors.New(C.GoString(&s.out.failure.text[0]))
	}
	return s.out.value != 0, nil
}
func (s *sdkLists) Insert(p, node, prev, next, depth int) error {
	_, e := s.call(C.X5_LIST_INSERT, p, node, prev, next, depth)
	return e
}
func (s *sdkLists) Pop(node, head int) error {
	_, e := s.call(C.X5_LIST_POP, -1, node, -1, head, 0)
	return e
}
func (s *sdkLists) Accept(p, node int) (bool, error) {
	return s.call(C.X5_LIST_EDGE, p, node, -1, -1, 0)
}

//export x5_go_list_flood
func x5_go_list_flood(token C.uintptr_t, ctx unsafe.Pointer, w, h, start, wx, wy C.int) C.int {
	owner := mapOwner(token)
	if owner == nil {
		return 0
	}
	if e := pathing.TraverseLists(int(w), int(h), int(start), wx != 0, wy != 0, &sdkLists{ctx: ctx}); e != nil {
		owner.fail(e)
		return 0
	}
	return 1
}
