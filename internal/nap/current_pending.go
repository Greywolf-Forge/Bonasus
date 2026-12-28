// SPDX-License-Identifier: MIT
package nap

import "fmt"

type UnsupportedCurrent struct{ Operation string }

func (e *UnsupportedCurrent) Error() string { return e.Operation }
func unsupportedCurrent(format string, args ...any) error {
	return &UnsupportedCurrent{Operation: fmt.Sprintf(format, args...)}
}
