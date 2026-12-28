package lsystem

import (
	"fmt"

	"strings"
)

func CompileEraMask(text string, eras []string) ([]bool, error) {
	for _, era := range eras {
		if !ascii(era) || era == "" {
			return nil, fmt.Errorf("unadmitted era type %q", era)
		}
	}
	return compileOrderedMask(text, "ERA_ALL", len(eras), func(token string) int32 {
		for i, era := range eras {
			if strings.EqualFold(token, era) {
				return int32(i)
			}
		}
		return -1
	})
}

func CompileArtStyleMask(text string, count int, typesEnum func(string) int32) ([]bool, error) {
	if typesEnum == nil {
		return nil, fmt.Errorf("ArtStyle mask requires TypesEnum lookup")
	}
	return compileOrderedMask(text, "ARTSTYLE_ALL", count, func(token string) int32 {
		return typesEnum(strings.ToUpper(token))
	})
}

func compileOrderedMask(text, all string, count int, lookup func(string) int32) ([]bool, error) {
	if !ascii(text) || count <= 0 {
		return nil, fmt.Errorf("mask requires ASCII text and nonempty domain")
	}
	mask := make([]bool, count)
	for _, token := range strings.Split(text, ",") {
		negative := strings.HasPrefix(token, "!")
		if negative {
			token = token[1:]
		}
		if strings.EqualFold(token, all) {

			for i := range mask {
				mask[i] = true
			}
			continue
		}
		i := lookup(token)
		if i == -1 {
			continue
		}
		if i < 0 || int64(i) >= int64(count) {
			return nil, fmt.Errorf("filter token %q resolved outside domain: %d/%d", token, i, count)
		}
		mask[i] = !negative
	}
	return mask, nil
}
