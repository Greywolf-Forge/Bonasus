package assets

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

const maxTableBytes int64 = 128 << 20

type extent struct{ start, end int64 }

func (l *layer) addArchive(name string) error {
	f, err := l.root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	r := bufio.NewReader(io.LimitReader(f, maxTableBytes))
	var version uint32
	if err = binary.Read(r, binary.LittleEndian, &version); err != nil {
		return err
	}
	pos := int64(4)
	switch version {
	case 2:
	case 4:
		var header [5]byte
		if _, err = io.ReadFull(r, header[:]); err != nil {
			return err
		}
		if string(header[:4]) != "FPK_" || header[4] != 1 {
			return fmt.Errorf("unsupported FPK v4 header %x", header)
		}
		pos += 5
	default:
		return fmt.Errorf("unsupported FPK version %d", version)
	}
	var count uint32
	if err = binary.Read(r, binary.LittleEndian, &count); err != nil {
		return err
	}
	pos += 4
	bound := min(maxTableBytes, stat.Size())

	if pos > bound || int64(count) > (bound-pos)/24 {
		return fmt.Errorf("FPK table cannot fit %d entries in %d bytes", count, bound-pos)
	}
	var header *catalogArchive
	if path.Dir(name) == l.scanRoot() {
		l.archives = append(l.archives, catalogArchive{name: l.retailRoot + enumName(name)})
		header = &l.archives[len(l.archives)-1]
	}
	var ranges []extent
	local := map[string]bool{}
	for i := uint32(0); i < count; i++ {
		var length uint32
		if err = binary.Read(r, binary.LittleEndian, &length); err != nil {
			return err
		}
		pos += 4
		pad := (4 - int64(length)%4) % 4
		size := int64(length) + pad + 16
		if length == 0 || size > bound-pos {
			return fmt.Errorf("invalid path length %d at entry %d (table byte budget %d)", length, i, bound)
		}
		raw := make([]byte, length)
		if _, err = io.ReadFull(r, raw); err != nil {
			return err
		}
		for j := range raw {
			raw[j]--
		}
		var padding [3]byte
		if _, err = io.ReadFull(r, padding[:pad]); err != nil {
			return err
		}
		if padding != [3]byte{byte(pad), 0, 0} {
			return fmt.Errorf("bad path padding at entry %d", i)
		}
		var fields [4]uint32
		if err = binary.Read(r, binary.LittleEndian, &fields); err != nil {
			return err
		}
		pos += size
		asset := strings.ReplaceAll(string(raw), "\\", "/")
		if len(asset) >= 7 && asciiFold(asset[:7]) == "assets/" {
			asset = asset[7:]
		}
		asset, err = cleanPath(asset)
		if err != nil {
			return err
		}
		key := asciiFold(asset)
		if local[key] {
			return fmt.Errorf("duplicate FPK path %q", asset)
		}
		local[key] = true
		ts := uint64(fields[1])<<32 | uint64(fields[0])
		start, sizeBytes := int64(fields[3]), int64(fields[2])
		end := start + sizeBytes
		if end > stat.Size() {
			return fmt.Errorf("FPK payload outside file: %q", asset)
		}
		ranges = append(ranges, extent{start, end})
		payload := packed{Source: Source{Layer: l.name, Overlay: l.overlay(), Path: asset, Archive: name, Offset: start, Size: sizeBytes}, time: ts, file: stat}
		if header != nil {
			header.entries = append(header.entries, catalogRecord{name: enumName(string(raw)), time: ts, nonempty: sizeBytes > 0, payload: payload})
		}
		if current, ok := l.packs[key]; sizeBytes != 0 && (!ok || ts > current.time) {
			l.packs[key] = payload
		}
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].start == ranges[j].start {
			return ranges[i].end < ranges[j].end
		}
		return ranges[i].start < ranges[j].start
	})
	for _, region := range ranges {
		if region.start < pos {
			return fmt.Errorf("FPK payload overlaps table or payload at %d", region.start)
		}
		pos = region.end
	}
	return nil
}
