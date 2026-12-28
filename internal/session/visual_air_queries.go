//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_sub_queries.h"
*/
import "C"

func (r visualAirReceiver) selectionLimit() (int32, error) {
	value, err := r.value(C.X5_UQ_SELECTION_LIMIT, 0, 0)
	return int32(value.integer), err
}
