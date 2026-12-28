package gfc

import (
	"fmt"
	"strings"
)

type WidgetHelpText string

func (h WidgetHelpText) CString() string {
	text, _, _ := strings.Cut(string(h), "\x00")
	return text
}

type WidgetHelpFormatBoundaryError struct{ Units int }

func (e *WidgetHelpFormatBoundaryError) Error() string {
	return fmt.Sprintf("owned WidgetData Help formatter has no known terminator at %d UTF-16 units", e.Units)
}

func (h WidgetHelpText) Format() (string, error) {
	text := h.CString()
	units := 0
	for _, r := range text {
		units++
		if r > 0xffff {
			units++
		}
		if units > 0x13fff {
			return "", nil
		}
	}
	if units&0x7ff == 0x7ff {
		return "", &WidgetHelpFormatBoundaryError{Units: units}
	}
	return text, nil
}

type PopupQueueHelpContext struct{ Serial uint64 }
