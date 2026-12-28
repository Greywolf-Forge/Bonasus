//go:build linux && cgo

package presentation

/*
#define _GNU_SOURCE
#include <langinfo.h>
#include <locale.h>
#include <stdlib.h>
#include <time.h>

static size_t x5_format_clock(locale_t locale, const char *format, int hour,
                              int minute, char *dest, size_t length) {
    struct tm wall = {0};
    wall.tm_hour = hour;
    wall.tm_min = minute;
    return strftime_l(dest, length, format, &wall, locale);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

func ClockText(now time.Time, force24, alarm bool) (string, error) {
	return localClockText("", now, force24, alarm)
}

var clockSeconds = regexp.MustCompile(`(%[EO]?M)([^%]*)%[EO]?S([\pL\pM]*)`)
var clockZone = regexp.MustCompile(`[[:space:]]*%[zZ]`)
var clockHour = regexp.MustCompile(`%(O?)([Il])`)

func minutePattern(full, ampm string, force24 bool) string {
	full = strings.NewReplacer("%r", ampm, "%T", "%H:%M:%S", "%R", "%H:%M").Replace(full)
	full = clockZone.ReplaceAllString(full, "")
	full = clockSeconds.ReplaceAllStringFunc(full, func(match string) string {
		fields := clockSeconds.FindStringSubmatch(match)

		suffix := strings.TrimSpace(fields[2])
		if strings.ContainsFunc(suffix, unicode.IsLetter) {
			return fields[1] + suffix
		}
		return fields[1]
	})
	if force24 {
		full = clockHour.ReplaceAllStringFunc(full, func(token string) string {
			if token[len(token)-1] == 'l' {
				return token[:len(token)-1] + "k"
			}
			return token[:len(token)-1] + "H"
		})
	}
	return strings.TrimSpace(full)
}

func localClockText(name string, now time.Time, force24, alarm bool) (string, error) {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	locale, err := C.newlocale(C.LC_TIME_MASK, n, nil)
	if locale == nil {
		return "", fmt.Errorf("open user's regional time format: %w", err)
	}
	defer C.freelocale(locale)
	pattern := minutePattern(C.GoString(C.nl_langinfo_l(C.T_FMT, locale)), C.GoString(C.nl_langinfo_l(C.T_FMT_AMPM, locale)), force24)
	if pattern == "" {
		return "", errors.New("empty regional clock format")
	}

	fmarked := C.CString("!" + pattern)
	defer C.free(unsafe.Pointer(fmarked))
	for size := 64; ; size *= 2 {
		b := make([]byte, size)
		length := C.x5_format_clock(locale, fmarked, C.int(now.Hour()), C.int(now.Minute()), (*C.char)(unsafe.Pointer(&b[0])), C.size_t(size))
		if length == 0 {
			continue
		}
		s := string(b[1:int(length)])
		if !utf8.ValidString(s) {
			return "", errors.New("regional clock produced non-UTF-8 text")
		}
		return finishClock(s, force24, alarm), nil
	}
}
