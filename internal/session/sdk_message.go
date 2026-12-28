//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "fmt"

func (h *services) emitSDKMessage(title, body string, modal bool) error {
	if modal {
		h.messages = append(h.messages, fmt.Sprintf("%s: %s", title, body))
	}
	if h.trace != nil {
		_, err := fmt.Fprintf(h.trace, "%s: %s\n", title, body)
		return err
	}
	return nil
}
