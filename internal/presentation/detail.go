package presentation

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

type DetailPoint struct{ At, Value float32 }

type DetailCurve []DetailPoint

func (c DetailCurve) At(x float32) float32 {
	if x < c[0].At {
		return c[0].Value
	}
	for i := 1; i < len(c); i++ {
		a, b := c[i-1], c[i]
		if a.At <= x && x < b.At {
			t := (float64(x) - float64(a.At)) / (float64(b.At) - float64(a.At))
			return float32((float64(b.Value)-float64(a.Value))*t + float64(a.Value))
		}
	}
	return c[len(c)-1].Value
}

func ReadDetailFaders(c *assets.Catalog, cp xmlhost.CodePage, names []string) (map[string]DetailFaderSource, error) {
	return readDetailFaders(c, cp, names, false)
}

func ReadCameraDetailFaders(c *assets.Catalog, cp xmlhost.CodePage) (map[string]DetailFaderSource, error) {
	return readDetailFaders(c, cp, []string{"DF_GLOBE_TERRAIN", "CAMERA_MAX_DISTANCE_FADER"}, true)
}

func ReadDetailCurves(c *assets.Catalog, cp xmlhost.CodePage, names []string, resolve func(string) (float32, error)) (map[string]DetailCurve, error) {
	sources, err := ReadDetailFaders(c, cp, names)
	if err != nil {
		return nil, err
	}
	return resolveDetailCurves(sources, resolve)
}

func ReadCameraDetailCurves(c *assets.Catalog, cp xmlhost.CodePage, resolve func(string) (float32, error)) (map[string]DetailCurve, error) {
	sources, err := ReadCameraDetailFaders(c, cp)
	if err != nil {
		return nil, err
	}
	return resolveDetailCurves(sources, resolve)
}

func resolveDetailCurves(sources map[string]DetailFaderSource, resolve func(string) (float32, error)) (map[string]DetailCurve, error) {
	result := make(map[string]DetailCurve, len(sources))
	for name, source := range sources {
		err := source.Variables.refresh(source.Keys, func() (float32, error) {
			if resolve == nil {
				return 0, fmt.Errorf("detail fader needs current %s", detailCameraMaximum)
			}
			return resolve(detailCameraMaximum)
		})
		if err != nil {
			return nil, fmt.Errorf("detail fader %s: %w", name, err)
		}
		result[name] = source.Keys
	}
	return result, nil
}

func firstCameraFader(row xmlhost.Cursor) DetailFaderSource {
	if row.ChildrenByTag("Name") != 1 || !row.Child() {
		return DetailFaderSource{}
	}
	var first DetailFaderSource
	for {
		switch {
		case row.IsComment() || row.Tag() == "Name":
		case row.Tag() != "Key" || row.NumChildren() != 0:
			return DetailFaderSource{}
		case first.Keys == nil:
			a, b, ok := strings.Cut(row.Text(), ",")
			if !ok || strings.HasPrefix(strings.TrimSpace(a), "%") || strings.HasPrefix(strings.TrimSpace(b), "%") {
				return DetailFaderSource{}
			}
			if first.appendKey(a, b) != nil {
				return DetailFaderSource{}
			}
		}
		if !row.Next() {
			return first
		}
	}
}

func readDetailFaders(c *assets.Catalog, cp xmlhost.CodePage, names []string, sky bool) (map[string]DetailFaderSource, error) {
	want := make(map[string]bool, len(names))
	for _, name := range names {
		want[name] = true
	}
	var cursor xmlhost.Cursor
	if e := cursor.LoadWithCodePage(c, "XML/Misc/CIV4DetailManager.xml", cp); e != nil {
		return nil, e
	}
	if cursor.Tag() != "DetailManagerInfos" || !cursor.ChildByTag("Fader") {
		return nil, errors.New("missing DetailManager faders")
	}
	result := make(map[string]DetailFaderSource, len(want))
	for {
		definition := cursor
		if !definition.ChildByTag("Name") {
			return nil, errors.New("unnamed detail fader")
		}
		name := definition.Text()
		if sky && (name == "DF_SKY" || name == "DF_GLOBE_MORPH") {
			if _, seen := result[name]; seen {
				result[name] = DetailFaderSource{}
			} else {
				result[name] = firstCameraFader(cursor)
			}
		}
		if want[name] {
			if _, prior := result[name]; prior {
				return nil, fmt.Errorf("duplicate detail fader %s", name)
			}
			var source DetailFaderSource
			keys := cursor
			if constant := cursor; constant.ChildByTag("Value") {
				text := constant.Text()
				if constant.NextSiblingByTag("Value") || keys.ChildByTag("Key") {
					return nil, fmt.Errorf("ambiguous constant detail fader %s", name)
				}
				if err := source.appendKey("0", text); err != nil {
					return nil, fmt.Errorf("detail fader %s: %w", name, err)
				}
			} else {
				if !keys.ChildByTag("Key") {
					return nil, fmt.Errorf("missing value or keys in detail fader %s", name)
				}
				for {
					a, b, ok := strings.Cut(keys.Text(), ",")
					if !ok {
						return nil, fmt.Errorf("invalid %s key %q", name, keys.Text())
					}
					if err := source.appendKey(a, b); err != nil {
						return nil, fmt.Errorf("detail fader %s: %w", name, err)
					}
					if !keys.NextSiblingByTag("Key") {
						break
					}
				}
			}
			result[name] = source
		}
		if !cursor.NextSiblingByTag("Fader") {
			break
		}
	}
	for _, name := range names {
		if len(result[name].Keys) == 0 {
			return nil, fmt.Errorf("active DetailManager has no fader %s", name)
		}
	}
	return result, nil
}
