package assets

import (
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"sort"
	"strings"
)

type catalogRecord struct {
	name     string
	time     uint64
	nonempty bool
	payload  packed
}
type catalogArchive struct {
	name    string
	entries []catalogRecord
}
type catalogOwner struct {
	name    string
	archive int
	entry   int
	time    uint64
	loose   Source
}
type catalogShape struct{ active, mask uint64 }

func shape(count, load int) catalogShape {
	active := uint64(1)
	if count > 0 {
		active = uint64(1 + (count-1)/load)
	}
	mask := uint64(1)
	for mask+1 < active {
		mask = 2*mask + 1
	}
	return catalogShape{active, mask}
}
func (s catalogShape) bucket(hash uint32) uint64 {
	v := uint64(hash) & s.mask
	if v >= s.active {
		v -= 1 + (s.mask >> 1)
	}
	return v
}
func enumName(s string) string { return strings.ReplaceAll(asciiFold(s), "/", "\\") }

func CatalogCRC(s string) uint32 { return ^crc32.ChecksumIEEE([]byte(s)) }

func catalogMatch(name, pattern string) bool {
	i, j, star, next := 0, 0, -1, 0
	for i < len(name) {
		if j < len(pattern) && (pattern[j] == '?' || pattern[j] == name[i]) {
			i++
			j++
			continue
		}
		if j < len(pattern) && pattern[j] == '*' {
			star = j
			next = i
			j++
			continue
		}
		if star < 0 {
			return false
		}
		next++
		i = next
		j = star + 1
	}
	for j < len(pattern) && pattern[j] == '*' {
		j++
	}
	return j == len(pattern)
}

func (l *layer) indexSourceEntries() error {
	if l.indexReady {
		return errors.New("native catalog index is already initialized")
	}
	winners := make(map[uint32]catalogOwner)

	unlisted := make(map[uint32]bool)
	err := fs.WalkDir(l.root.FS(), l.scanRoot(), func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		logical := enumName(name)
		key := CatalogCRC(logical)
		if unlisted[key] {
			l.indirect = true
		}

		if !d.Type().IsRegular() || packagedProvider(name) {
			if _, alias := winners[key]; alias || (!d.IsDir() && !d.Type().IsRegular()) {
				l.indirect = true
			}
			unlisted[key] = true
			return nil
		}
		stat, err := d.Info()
		if err != nil {
			return err
		}
		if uint32(stat.Size()) == 0 {
			if _, alias := winners[key]; alias {
				l.indirect = true
			}
			unlisted[key] = true
			return nil
		}
		if prev, ok := winners[key]; ok {
			return fmt.Errorf("unqualified loose enumeration collision %q and %q in %s", prev.name, name, l.name)
		}
		winners[key] = catalogOwner{name: logical, archive: -1, entry: -1, loose: Source{Layer: l.name, Overlay: l.overlay(), Path: name, Size: stat.Size()}}
		return nil
	})
	if err != nil {
		return err
	}
	var contributing []int
	for a, archive := range l.archives {
		added := false
		for row, rec := range archive.entries {
			if !rec.nonempty {
				continue
			}
			key := CatalogCRC(rec.name)
			prior, ok := winners[key]
			if ok && (prior.archive < 0 || rec.time <= prior.time) {
				continue
			}
			winners[key] = catalogOwner{name: rec.name, archive: a, entry: row, time: rec.time}
			added = true
		}
		if added {
			contributing = append(contributing, a)
		}
	}
	l.winners, l.contributing = winners, contributing
	l.indexReady = true
	return nil
}

func (l *layer) freshNames() ([]string, error) {
	if !l.indexReady {
		return nil, errors.New("native catalog index is incomplete")
	}
	if l.fresh != nil {
		return l.fresh, nil
	}
	winners := l.winners
	contributing := append([]int(nil), l.contributing...)
	filesShape := shape(len(winners), 4)
	keys := make([]uint32, 0, len(winners))
	for key, winner := range winners {
		if winner.archive < 0 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		ba, bb := filesShape.bucket(a^0xdeadbeef), filesShape.bucket(b^0xdeadbeef)
		if ba != bb {
			return ba < bb
		}
		return a < b
	})
	list := make([]string, 0, len(winners))
	for _, key := range keys {
		list = append(list, winners[key].name)
	}
	archivesShape := shape(len(contributing), 3)
	if l.scope != "" && l.retailRoot == "" && archivesShape.active > 1 {
		return nil, errors.New("CustomAssets archive traversal needs its original Windows root to order multiple FPK buckets")
	}
	sort.Slice(contributing, func(i, j int) bool {
		a, b := l.archives[contributing[i]].name, l.archives[contributing[j]].name
		ba, bb := archivesShape.bucket(CatalogCRC(a)), archivesShape.bucket(CatalogCRC(b))
		if ba != bb {
			return ba < bb
		}
		return a < b
	})
	for _, a := range contributing {
		for _, rec := range l.archives[a].entries {
			if winning, found := winners[CatalogCRC(rec.name)]; found && winning.archive == a {
				list = append(list, rec.name)
			}
		}
	}
	l.fresh = list
	return list, nil
}

func (c *Catalog) Enumerate(pattern string) ([]string, error) {
	if pattern == "" || strings.IndexByte(pattern, 0) >= 0 {
		return nil, errors.New("invalid catalog wildcard")
	}
	pattern = enumName(pattern)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, fs.ErrClosed
	}
	var matches []string
	for i := len(c.layers) - 1; i >= 0; i-- {
		files, err := c.layers[i].freshNames()
		if err != nil {
			return nil, err
		}
		for _, name := range files {
			if catalogMatch(name, pattern) {
				matches = append(matches, name)
			}
		}
	}
	return matches, nil
}
