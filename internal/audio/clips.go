package audio

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

type Clips struct {
	types         sourceOrdinals
	positions     sourceOrdinals
	positionsErr  error
	driver        driverConfig
	vfs           *assets.Catalog
	rows          []xmlhost.Cursor
	sounds        map[string]xmlhost.Cursor
	resident      map[string]*residentFamily
	context       []*residentFamily
	rng           uint32
	cp            xmlhost.CodePage
	spatialRows   []xmlhost.Cursor
	soundscapes   []soundscapeScript
	spatialConfig spatialMixConfig
}

func OpenClips(vfs *assets.Catalog, cp xmlhost.CodePage, seed uint32) (*Clips, error) {
	bank := &Clips{vfs: vfs, sounds: make(map[string]xmlhost.Cursor), rng: seed, cp: cp}
	var s xmlhost.Cursor
	if err := s.LoadWithCodePage(vfs, "XML/Audio/AudioDefines.xml", cp); err != nil {
		return nil, err
	}
	bank.driver = readDriverConfig(s)
	bank.positions, bank.positionsErr = readSourceOrdinals(s, "PositionTypes", "PositionType")
	bank.spatialConfig = readSpatialMixConfig(s)
	var err error
	bank.types, err = readSourceOrdinals(s, "SoundTypes", "SoundType")
	if err != nil {
		return nil, err
	}
	if s.Tag() != "AudioDefines" || s.ChildrenByTag("SoundDatas") != 1 || !s.ChildByTag("SoundDatas") {
		return nil, errors.New("missing AudioDefines/SoundDatas")
	}
	if err := visitRows(s, "SoundData", func(c xmlhost.Cursor) error {
		id, err := field(c, "SoundID")
		if err != nil {
			return err
		}
		k := fold(id)
		if _, ok := bank.sounds[k]; !ok {
			bank.sounds[k] = c
			bank.indexResident(k, c)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := s.LoadWithCodePage(vfs, schemas[TwoD].file, cp); err != nil {
		return nil, err
	}
	if s.Tag() != schemas[TwoD].root {
		return nil, errors.New("invalid Audio2DScripts root")
	}
	if err := visitRows(s, schemas[TwoD].record, func(c xmlhost.Cursor) error { bank.rows = append(bank.rows, c); return nil }); err != nil {
		return nil, err
	}
	return bank, nil
}
func visitRows(c xmlhost.Cursor, tag string, visit func(xmlhost.Cursor) error) error {
	if !c.Child() {
		return nil
	}
	for {
		if !c.IsComment() {
			if c.Tag() != tag {
				return fmt.Errorf("unexpected audio row %s", c.Tag())
			}
			if err := visit(c); err != nil {
				return err
			}
		}
		if !c.Next() {
			return nil
		}
	}
}

type clip struct {
	skipped   bool
	streamed  bool
	stream    io.ReadSeekCloser
	source    assets.Source
	data      []byte
	spatial   *spatialVoice
	gain      float32
	loop      bool
	groupLoop bool
	delay     soundRange
	due       float32
}

func (b *Clips) draw(maximum uint32) uint32 {
	b.rng = b.rng*214013 + 2531011
	return uint32(uint64(b.rng) * uint64(maximum) >> 32)
}

type emptySoundFamily struct{ base string }

func (e emptySoundFamily) Error() string { return fmt.Sprintf("%s: %v", e.base, fs.ErrNotExist) }
func (e emptySoundFamily) Unwrap() error { return fs.ErrNotExist }

func (b *Clips) variants(base string) ([]string, error) {
	last := path.Base(strings.ReplaceAll(base, "\\", "/"))
	if last == "." || last == ".." {
		return nil, fmt.Errorf("invalid audio basename %q", base)
	}
	base, err := assets.CleanAssetPath(base)
	if err != nil {
		return nil, err
	}
	probe := func(path string) (bool, error) {
		f, _, err := b.vfs.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, f.Close()
	}
	for _, ext := range []string{".wav", ".mp3"} {
		var paths []string
		for i := 0; ; i++ {
			file := fmt.Sprintf("%s-%03d%s", base, i, ext)
			ok, err := probe(file)
			if err != nil {
				return nil, err
			}
			if !ok {
				break
			}
			paths = append(paths, file)
		}
		if len(paths) > 0 {
			return paths, nil
		}
		file := base + ext
		if ok, err := probe(file); err != nil {
			return nil, err
		} else if ok {
			return []string{file}, nil
		}
	}
	return nil, emptySoundFamily{base}
}
func (b *Clips) category(p Play) (int, error) {
	rows := b.rows
	if p.Category == ThreeD {
		if err := b.readSpatialRows(); err != nil {
			return -1, err
		}
		rows = b.spatialRows
	} else if p.Category != TwoD {
		return -1, fmt.Errorf("physical category %d unavailable", p.Category)
	}
	if p.Ordinal < 0 || int64(p.Ordinal) >= int64(len(rows)) {
		return -1, fmt.Errorf("audio row %d out of range", p.Ordinal)
	}
	ordinal, err := b.types.field(rows[p.Ordinal], "SoundType")
	if err != nil || ordinal < 0 {
		return -1, err
	}
	return ordinal + 1, nil
}
func (b *Clips) load(p Play) (clip, error) { return b.prepare(p, preparation{}) }

func (b *Clips) prepare(p Play, phase preparation) (clip, error) {
	if p.Category == ThreeD {
		return b.prepareSpatial(p, phase)
	}
	if p.Category != TwoD {
		return clip{}, fmt.Errorf("%s: physical category %d unavailable", p.ScriptID, p.Category)
	}
	if p.Ordinal < 0 || int64(p.Ordinal) >= int64(len(b.rows)) {
		return clip{}, fmt.Errorf("2D script ordinal %d unavailable", p.Ordinal)
	}
	row := b.rows[p.Ordinal]
	id, err := field(row, "ScriptID")
	if err != nil || fold(id) != fold(p.ScriptID) {
		return clip{}, fmt.Errorf("2D script %d identity does not match %q", p.Ordinal, p.ScriptID)
	}
	source, err := b.scriptSource(row, false)
	if err != nil {
		return clip{}, err
	}
	number := func(tag string) (float64, error) {
		v, e := field(row, tag)
		if e != nil {
			return 0, e
		}
		return strconv.ParseFloat(v, 32)
	}

	for _, group := range []struct {
		value float64
		tags  []string
	}{
		{0, []string{"iPitchChangeDown", "iPitchChangeUp", "bTaperForSoundtracks", "iLengthOfSound", "fMinWetLevel", "fMaxWetLevel"}},
		{1, []string{"fMinDryLevel", "fMaxDryLevel"}},
		{-1, []string{"iMinLeftPan", "iMaxLeftPan", "iMinRightPan", "iMaxRightPan"}},
	} {
		for _, tag := range group.tags {
			v, e := number(tag)
			if e != nil {
				return clip{}, e
			}
			if v != group.value {
				return clip{}, fmt.Errorf("%s has unsupported %s=%v", id, tag, v)
			}
		}
	}
	integer := func(tag string) (int64, error) {
		v, e := field(row, tag)
		if e != nil {
			return 0, e
		}
		return strconv.ParseInt(v, 10, 32)
	}
	lo, err := integer("iMinVolume")
	if err != nil {
		return clip{}, err
	}
	hi, err := integer("iMaxVolume")
	if err != nil {
		return clip{}, err
	}
	if lo < 0 || hi < lo {
		return clip{}, fmt.Errorf("%s: invalid volume %d..%d", id, lo, hi)
	}
	loop, err := integer("bLooping")
	if err != nil {
		return clip{}, err
	}
	minimum, err := integer("iMinTimeDelay")
	if err != nil {
		return clip{}, err
	}
	maximum, err := integer("iMaxTimeDelay")
	if err != nil {
		return clip{}, err
	}
	delay, err := loopDelay(loop != 0, soundRange{int32(minimum), int32(maximum)})
	if err != nil {
		return clip{}, err
	}
	skip, err := integer("iNotPlayPercent")
	if err != nil {
		return clip{}, err
	}
	payload, err := b.prepareVariant(phase, source, int32(skip), clip{loop: loop != 0, delay: delay, groupLoop: maximum <= 0})
	if err != nil || payload.skipped {
		return payload, err
	}
	payload.gain = float32((soundRange{int32(lo), int32(hi)}).sample(b)) * float32(.01)
	b.draw(0)
	b.draw(0)
	b.draw(0)
	return payload, nil
}

func (b *Clips) prepareVariant(phase preparation, source scriptSource, skip int32, spec clip) (clip, error) {
	admitted, err := phase.admit(b, spec.delay, skip)
	if err != nil {
		return clip{}, err
	}
	if !admitted {
		return clip{skipped: true}, nil
	}
	if source.missing != nil {

		b.draw(0)
		return clip{}, source.missing
	}
	var paths []string
	if source.resident != nil {
		err = source.resident.load(b)
		paths = source.resident.paths
	} else {
		paths, err = b.variants(source.name)
	}
	if err != nil {
		var empty emptySoundFamily
		if errors.As(err, &empty) {
			b.draw(0)
		}
		return clip{}, err
	}
	if uint64(len(paths)) > math.MaxInt32 {
		return clip{}, errors.New("audio variants exceed the original signed ordinal")
	}
	spec.streamed = source.kind == loadStream
	index := b.draw(uint32(len(paths)))
	var payload clip
	if source.resident != nil {
		payload, err = source.resident.payloads[index].borrow(spec)
	} else {
		payload, err = b.readPayload(paths[index], spec)
	}
	if err != nil {
		return clip{}, err
	}
	payload.due = phase.deadline(b, spec.delay)
	return payload, nil
}

func (b *Clips) readPayload(path string, soundClip clip) (clip, error) {
	f, source, err := b.vfs.Open(path)
	if err != nil {
		return clip{}, err
	}
	soundClip.source = source
	if strings.HasSuffix(path, ".mp3") {
		sourceReader, ok := f.(io.ReadSeekCloser)
		if !ok {
			f.Close()
			return clip{}, errors.New("MP3 source is not seekable")
		}
		soundClip.stream = sourceReader
		return soundClip, nil
	}
	data, readErr := io.ReadAll(f)
	if err = errors.Join(readErr, f.Close()); err != nil {
		return clip{}, err
	}
	soundClip.data = data
	return soundClip, nil
}
