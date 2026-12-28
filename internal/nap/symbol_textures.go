// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"
)

func (r *Rig) SymbolTextureSources() *[3]string {
	records := r.geometry.Walk.Records
	var prop int32
	found := r.firstObject(func(i int) bool {
		refs := records[i].References

		for j := len(refs) - 1; j >= 0; j-- {
			link := refs[j]
			if strings.HasPrefix(link.Role, "property[") && link.Value >= 0 && records[link.Value].Type == "NiTexturingProperty" {
				prop = link.Value
				return true
			}
		}
		return false
	})
	if found < 0 {
		return nil
	}
	var paths [3]string
	for stage := range paths {
		tex := recordLink(records[prop], fmt.Sprintf("texture[%d].source", stage))
		if tex >= 0 {
			paths[stage] = records[tex].ExternalTexture
		}
	}
	return &paths
}
