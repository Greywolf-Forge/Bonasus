// SPDX-License-Identifier: MIT
package terrain

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
)

type WaterAppearance struct {
	Source                           assets.Source
	Normal, Coast, Grid, Environment string
	Scale, U, V                      float32
}

type waterAppearanceRow struct {
	Normal      []string `xml:"WaterNormalTexture"`
	Coast       []string `xml:"WaterTransitionTexture"`
	Grid        []string `xml:"WaterGridTexture"`
	Environment []string `xml:"WaterEnvironmentTexture"`
	Scale       []string `xml:"TextureScaling"`
	U           []string `xml:"URate"`
	V           []string `xml:"VRate"`
}

func LoadWaterAppearance(c *assets.Catalog, path string, index int) (WaterAppearance, error) {
	if c == nil || index < 0 {
		return WaterAppearance{}, errors.New("water appearance requires a catalog and nonnegative row")
	}
	f, src, err := c.Open(path)
	if err != nil {
		return WaterAppearance{}, err
	}
	out, readErr := decodeWaterAppearance(f, index)
	if err = errors.Join(readErr, f.Close()); err != nil {
		return WaterAppearance{}, fmt.Errorf("water appearance %s row %d: %w", src.Path, index, err)
	}
	out.Source = src
	return out, nil
}

func decodeWaterAppearance(r io.Reader, index int) (WaterAppearance, error) {
	var doc struct {
		XMLName xml.Name             `xml:"Civ4WaterPlaneInfos"`
		Rows    []waterAppearanceRow `xml:"WaterPlaneInfos>WaterPlaneInfo"`
	}
	dec := xml.NewDecoder(r)
	if err := dec.Decode(&doc); err != nil {
		return WaterAppearance{}, err
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return WaterAppearance{}, err
		}
		switch v := tok.(type) {
		case xml.Comment, xml.ProcInst:
			continue
		case xml.CharData:
			if strings.TrimSpace(string(v)) == "" {
				continue
			}
		}
		return WaterAppearance{}, errors.New("trailing water document content")
	}
	if index < 0 || index >= len(doc.Rows) {
		return WaterAppearance{}, fmt.Errorf("water row %d outside %d rows", index, len(doc.Rows))
	}
	row := doc.Rows[index]
	var out WaterAppearance
	for _, item := range []struct {
		role   string
		values []string
		dst    *string
	}{
		{"normal", row.Normal, &out.Normal}, {"coast", row.Coast, &out.Coast},
		{"grid", row.Grid, &out.Grid}, {"environment", row.Environment, &out.Environment},
	} {
		if len(item.values) != 1 {
			return WaterAppearance{}, fmt.Errorf("expected one %s texture", item.role)
		}
		path, err := assets.CleanAssetPath(strings.TrimSpace(item.values[0]))
		if err != nil {
			return WaterAppearance{}, fmt.Errorf("%s texture: %w", item.role, err)
		}
		*item.dst = path
	}
	for _, item := range []struct {
		name   string
		values []string
		dst    *float32
	}{
		{"scale", row.Scale, &out.Scale}, {"U rate", row.U, &out.U}, {"V rate", row.V, &out.V},
	} {
		if len(item.values) != 1 {
			return WaterAppearance{}, fmt.Errorf("expected one water %s", item.name)
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(item.values[0]), 32)
		if err != nil || !finite(float32(value)) {
			return WaterAppearance{}, fmt.Errorf("invalid water %s", item.name)
		}
		*item.dst = float32(value)
	}
	if out.Scale <= 0 {
		return WaterAppearance{}, errors.New("water texture scale must be positive")
	}
	return out, nil
}
