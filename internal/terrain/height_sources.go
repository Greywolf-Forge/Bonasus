package terrain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"

	"bonasusx5/internal/assets"
)

type heightPatch [16 * 16]byte
type HeightSources struct {
	families [8][]heightPatch
	masks    [16]heightPatch
	canyons  [32]heightPatch
}

const (
	ocean = iota
	flat
	hill
	peak
	coast1
	coast3
	coast5
	coast7
)

func readHeights(c *assets.Catalog, path string, width, height int) ([]byte, error) {
	file, _, err := c.Open(path)
	if err != nil {
		return nil, err
	}

	limit := int64(18 + 255 + 256*3 + width*height + 26)
	raw, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	pix, err := heightTGA(raw, width, height)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return pix, nil
}
func heightTGA(raw []byte, w, h int) ([]byte, error) {
	if len(raw) < 18 {
		return nil, io.ErrUnexpectedEOF
	}
	u := binary.LittleEndian.Uint16
	if raw[1] != 1 || raw[2] != 1 || u(raw[3:]) != 0 || u(raw[5:]) != 256 || raw[7] != 24 || int(u(raw[12:])) != w || int(u(raw[14:])) != h || raw[16] != 8 || raw[17]&0xcf != 0 && raw[17]&0xcf != 8 {
		return nil, errors.New("unsupported indexed terrain TGA descriptor")
	}
	palette := 18 + int(raw[0])
	payload := palette + 3*256
	end := payload + w*h
	if end > len(raw) {
		return nil, io.ErrUnexpectedEOF
	}
	for i := 0; i < 256; i++ {
		for _, v := range raw[palette+i*3 : palette+i*3+3] {
			if v != byte(i) {
				return nil, errors.New("terrain TGA requires identity gray palette")
			}
		}
	}
	if tail := raw[end:]; len(tail) != 0 && !(len(tail) == 26 && bytes.Equal(tail[:8], make([]byte, 8)) && string(tail[8:]) == "TRUEVISION-XFILE.\x00") {
		return nil, errors.New("unsupported terrain TGA footer")
	}
	pix := make([]byte, w*h)
	for y := range h {
		sy := y
		if raw[17]&0x20 == 0 {
			sy = h - y - 1
		}
		for x := range w {
			sx := x
			if raw[17]&0x10 != 0 {
				sx = w - 1 - x
			}
			pix[y*w+x] = raw[payload+sy*w+sx]
		}
	}
	return pix, nil
}

func LoadHeightSources(c *assets.Catalog) (*HeightSources, error) {
	if c == nil {
		return nil, errors.New("missing terrain asset catalog")
	}
	var out HeightSources
	paths := [...]string{"Ocean1_", "flats/flat1_", "hills/hill1_", "peaks/Peak_", "Coasts/CoastTile1_0", "Coasts/CoastTile3_0", "Coasts/CoastTile5_0", "Coasts/CoastTile7_0"}
	const root = "Art/Terrain/heightmap/"
	for k, prefix := range paths {
		for n := 1; ; n++ {
			pix, err := readHeights(c, root+prefix+strconv.Itoa(n)+".tga", 16, 16)
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			if err != nil {
				return nil, err
			}
			out.families[k] = append(out.families[k], heightPatch(pix))
		}
		if len(out.families[k]) == 0 {
			return nil, fmt.Errorf("empty terrain source family %s", prefix)
		}
	}
	for i := range out.masks {
		pix, err := readHeights(c, fmt.Sprintf("%sCoastBlendMasks/CoastScaleMask%02d.tga", root, i), 16, 16)
		if err != nil {
			return nil, err
		}
		out.masks[i] = heightPatch(pix)
	}
	atlas, err := readHeights(c, "Art/Terrain/Routes/Rivers/Canyons.tga", 64, 128)
	if err != nil {
		return nil, err
	}
	for i := range out.canyons {
		for y := range 16 {
			a := (i/4*16+y)*64 + i%4*16
			copy(out.canyons[i][y*16:y*16+16], atlas[a:a+16])
		}
	}
	return &out, nil
}
