// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func spatialMipSamplerBudget(code string, nativeUnits *uint32) (uint32, error) {
	if !strings.HasPrefix(strings.TrimSpace(code), "shader_type spatial;") || !strings.Contains(code, "_mip_") {
		return 0, nil
	}
	limit := "unknown"
	if nativeUnits != nil {
		limit = fmt.Sprint(*nativeUnits)
	}
	var used uint32
	for _, statement := range strings.Split(code, ";") {
		if !strings.Contains(statement, "uniform") {
			continue
		}

		_, declaration, _ := strings.Cut(statement, "uniform")
		head, _, _ := strings.Cut(declaration, ":")
		fields := strings.Fields(head)
		if len(fields) == 0 {
			continue
		}
		kind := fields[0]
		if (kind == "lowp" || kind == "mediump" || kind == "highp") && len(fields) > 1 {
			kind = fields[1]
		}
		if !strings.Contains(kind, "sampler") {
			continue
		}
		known := len(declaration) > 0 && strings.ContainsAny(declaration[:1], " \t\r\n") &&
			len(fields) == 2 && fields[0] == "sampler2D" && !strings.ContainsAny(declaration, "[]")
		if known {
			for i, c := range fields[1] {
				if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || (i > 0 && c >= '0' && c <= '9')) {
					known = false
					break
				}
			}
		}
		if !known {
			return 0, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("partial spatial sampler budget U=unknown N=%s reserve=11: unqualified sampler declaration %q", limit, strings.TrimSpace(statement))}
		}
		used++
	}
	if used == 0 || nativeUnits == nil || *nativeUnits < 11 || used > *nativeUnits-11 {
		return used, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("partial spatial sampler budget U=%d N=%s reserve=11 is unavailable or exceeded", used, limit)}
	}
	return used, nil
}
