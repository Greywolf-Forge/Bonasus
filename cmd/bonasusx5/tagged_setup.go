package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/save"
)

type taggedSlot struct {
	Civilization, Leader                           string
	Team, Handicap, Color, ArtStyle, Status, Claim int
	Playable, Minor                                bool
}

type taggedSetup struct {
	Slots                                            []taggedSlot
	ClassMaps, TypeNames, Revision                   int
	AssetChecksum                                    uint32
	Modules, GameType                                int
	MapScript                                        string
	WBMapNoPlayers                                   bool
	WorldSize, Climate, SeaLevel, Era                int
	GameSpeed, TurnTimer, Calendar                   int
	GameSpeedType                                    string
	CustomMapOptions, HiddenMapOptions, Victories    int
	GameOptions, MPOptions                           map[string]bool
	StatReporting                                    bool
	GameTurn, MaxTurns, PitbossTurnTime, TargetScore int
	MaxCityElimination, AdvancedStartPoints          int
	BytesRead                                        int
}

func pinnedTaggedFile(path, digest string) (*os.File, error) {
	f, err := platform.OpenImage(path)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil || !gamecore.ApprovedImage(digest, path, fmt.Sprintf("%x", hash.Sum(nil))) {
		f.Close()
		return nil, errors.Join(fmt.Errorf("unmatched tagged reader file %s", path), err)
	}
	return f, nil
}

func sendTaggedAsset(w io.Writer, c *assets.Catalog, name string) error {
	f, _, err := c.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return binary.Write(w, binary.LittleEndian, int64(-1))
	}
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 256 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(raw) > limit {
		return errors.New("tagged XML exceeds v1 asset budget")
	}
	if err = binary.Write(w, binary.LittleEndian, int64(len(raw))); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

type taggedRegistry struct {
	speeds, game, mp, civs, leaders []string
}

func taggedTypes(src io.Reader, kind string) ([]string, error) {
	const budget = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(src, budget+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > budget {
		return nil, errors.New("tagged XML exceeds budget")
	}
	type entry struct {
		Types []string `xml:"Type"`
	}
	var doc struct {
		XMLName xml.Name
		Civs    []entry `xml:"CivilizationInfos>CivilizationInfo"`
		Leaders []entry `xml:"LeaderHeadInfos>LeaderHeadInfo"`
		Speeds  []entry `xml:"GameSpeedInfos>GameSpeedInfo"`
		Game    []entry `xml:"GameOptionInfos>GameOptionInfo"`
		MP      []entry `xml:"MPOptionInfos>MPOptionInfo"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var entries []entry
	switch kind {
	case "CivilizationInfos":
		entries = doc.Civs
	case "LeaderHeadInfos":
		entries = doc.Leaders
	case "GameSpeedInfo":
		entries = doc.Speeds
	case "GameOptionInfos":
		entries = doc.Game
	case "MPOptionInfos":
		entries = doc.MP
	}
	if doc.XMLName.Local != "Civ4"+kind || len(entries) == 0 {
		return nil, fmt.Errorf("invalid or empty %s registry", kind)
	}
	names := make([]string, len(entries))
	seen := make(map[string]bool)
	for i, e := range entries {
		if len(e.Types) != 1 {
			return nil, fmt.Errorf("expected one %s Type at %d", kind, i)
		}
		name := strings.TrimSpace(e.Types[0])
		if name == "" || seen[name] {
			return nil, fmt.Errorf("invalid or duplicate %s Type at %d", kind, i)
		}
		seen[name] = true
		names[i] = name
	}
	return names, nil
}

func loadTaggedRegistry(c *assets.Catalog) (taggedRegistry, error) {
	var r taggedRegistry
	for _, spec := range []struct {
		dir, kind  string
		dest       *[]string
		requireMod bool
	}{
		{"GameInfo", "GameSpeedInfo", &r.speeds, true},
		{"GameInfo", "GameOptionInfos", &r.game, true},
		{"GameInfo", "MPOptionInfos", &r.mp, false},
		{"Civilizations", "CivilizationInfos", &r.civs, true},
		{"Civilizations", "LeaderHeadInfos", &r.leaders, true},
	} {
		f, source, err := c.Open("XML/" + spec.dir + "/CIV4" + spec.kind + ".xml")
		if err != nil {
			return r, err
		}
		if spec.requireMod && !strings.EqualFold(source.Layer, c.ModName()) {
			f.Close()
			return r, fmt.Errorf("missing mod %s registry", spec.kind)
		}
		*spec.dest, err = taggedTypes(f, spec.kind)
		f.Close()
		if err != nil {
			return r, fmt.Errorf("%s: %w", spec.kind, err)
		}
	}
	return r, nil
}

func sendTaggedRegistry(dst io.Writer, registry taggedRegistry) error {
	w := bufio.NewWriter(dst)
	for _, types := range [][]string{registry.speeds, registry.game, registry.mp, registry.civs, registry.leaders} {
		if err := binary.Write(w, binary.LittleEndian, uint32(len(types))); err != nil {
			return err
		}
		for _, name := range types {
			if err := binary.Write(w, binary.LittleEndian, uint32(len(name))); err != nil {
				return err
			}
			if _, err := w.WriteString(name); err != nil {
				return err
			}
		}
	}
	return w.Flush()
}

func taggedOptionValues(names []string, bits string) (map[string]bool, error) {
	if len(bits) != len(names) {
		return nil, errors.New("native option count disagrees with XML")
	}
	values := make(map[string]bool, len(names))
	for i, name := range names {
		if bits[i] != '0' && bits[i] != '1' {
			return nil, fmt.Errorf("invalid native flag for %s", name)
		}
		values[name] = bits[i] == '1'
	}
	return values, nil
}

func taggedSlots(fields []string, registry taggedRegistry) ([]taggedSlot, error) {
	const width = 10
	if len(fields) == 0 {
		return nil, errors.New("missing native slot table")
	}
	n, err := strconv.Atoi(fields[0])
	fields = fields[1:]
	if err != nil || n <= 0 || len(fields)%width != 0 || n != len(fields)/width {
		return nil, errors.New("invalid native slot count")
	}
	slots := make([]taggedSlot, n)
	for i := range slots {
		var v [width]int
		for j, word := range fields[i*width : (i+1)*width] {
			value, err := strconv.ParseInt(word, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("invalid slot %d field %d", i, j)
			}
			v[j] = int(value)
		}

		if v[0] < -1 || v[0] >= len(registry.civs) || v[1] < -1 || v[1] >= len(registry.leaders) ||
			v[2] < -1 || v[2] >= n || v[6] < 0 || v[6] > 3 || v[7] < 0 || v[7] > 2 ||
			v[8] < 0 || v[8] > 1 || v[9] < 0 || v[9] > 1 {
			return nil, fmt.Errorf("invalid tagged player slot %d", i)
		}
		slot := taggedSlot{Team: v[2], Handicap: v[3], Color: v[4], ArtStyle: v[5], Status: v[6], Claim: v[7], Playable: v[8] != 0, Minor: v[9] != 0}
		if v[0] >= 0 {
			slot.Civilization = registry.civs[v[0]]
		}
		if v[1] >= 0 {
			slot.Leader = registry.leaders[v[1]]
		}
		slots[i] = slot
	}
	return slots, nil
}

func parseTaggedSetup(line string, h save.TaggedInitHeader, size int, registry taggedRegistry) (*taggedSetup, error) {
	var r taggedSetup
	var start, wb int
	var encoded, game, mp string
	var stats int
	const headerFields = 29
	fields := strings.Fields(line)
	if len(fields) <= headerFields {
		return nil, errors.New("incomplete native setup")
	}
	n, err := fmt.Sscan(line, &start, &r.ClassMaps, &r.TypeNames, &r.Revision, &r.AssetChecksum, &r.Modules, &r.GameType, &wb, &r.WorldSize, &r.Climate, &r.SeaLevel, &r.Era, &r.BytesRead,
		&r.GameSpeed, &r.TurnTimer, &r.Calendar, &r.CustomMapOptions, &r.HiddenMapOptions, &r.Victories,
		&game, &mp, &stats, &r.GameTurn, &r.MaxTurns, &r.PitbossTurnTime, &r.TargetScore, &r.MaxCityElimination, &r.AdvancedStartPoints, &encoded)
	if err != nil || n != headerFields || start != h.PayloadOffset || r.ClassMaps != h.ClassMaps || r.TypeNames != h.TypeNames || r.BytesRead <= start || r.BytesRead != size || len(encoded)%4 != 0 || wb < 0 || wb > 1 {
		return nil, errors.New("native tagged setup disagrees with InitCore envelope")
	}
	if r.GameSpeed < 0 || r.GameSpeed >= len(registry.speeds) || r.TurnTimer < 0 || r.Calendar < 0 || r.HiddenMapOptions < 0 || r.HiddenMapOptions > r.CustomMapOptions || r.Victories < 0 {
		return nil, errors.New("invalid native tagged game settings")
	}
	if stats < 0 || stats > 1 || r.GameTurn < 0 || r.MaxTurns < 0 {
		return nil, errors.New("invalid tagged turn settings")
	}
	r.StatReporting = stats != 0
	r.GameSpeedType = registry.speeds[r.GameSpeed]
	r.GameOptions, err = taggedOptionValues(registry.game, game)
	if err != nil {
		return nil, err
	}
	r.MPOptions, err = taggedOptionValues(registry.mp, mp)
	if err != nil {
		return nil, err
	}
	r.Slots, err = taggedSlots(fields[headerFields:], registry)
	if err != nil {
		return nil, err
	}
	var words []uint16
	for len(encoded) > 0 {
		code, err := strconv.ParseUint(encoded[:4], 16, 16)
		if err != nil {
			return nil, err
		}
		words = append(words, uint16(code))
		encoded = encoded[4:]
	}
	r.MapScript = string(utf16.Decode(words))
	r.WBMapNoPlayers = wb != 0
	return &r, nil
}

func inspectTaggedSetup(c *assets.Catalog, e *save.Envelope, h save.TaggedInitHeader) (*taggedSetup, error) {
	required, err := save.ModName(string(e.RequiredMod))
	if err != nil || !strings.EqualFold(required, c.ModName()) {
		return nil, fmt.Errorf("saved mod %q differs from active mod %q", required, c.ModName())
	}
	_, rules, path, err := gamecore.MountedFiles(c)
	if err != nil {
		return nil, err
	}
	image, ok := gamecore.TaggedSetupImage(rules)
	if !ok || path == "" || campaignRun == nil {
		return nil, errors.New("no installed native tagged setup reader for these rules")
	}
	if !h.IsANDInit() || len(e.InitCore) > 256<<20 {
		return nil, errors.New("unsupported tagged InitCore profile")
	}
	registry, err := loadTaggedRegistry(c)
	if err != nil {
		return nil, err
	}
	native, err := pinnedTaggedFile(path, image)
	if err != nil {
		return nil, err
	}
	defer native.Close()
	root, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	cache, err := os.MkdirTemp("", "x5-tagged-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(cache)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, platform.Self(), "sdk-tagged-init", rules, root, cache)
	if err = platform.PassImage(cmd, native); err != nil {
		return nil, err
	}
	cmd.Dir = cache
	cmd.Env = hostenv.WithLibraries([]string{"TMPDIR=" + cache, "TMP=" + cache, "TEMP=" + cache})
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			cmd.Wait()
		}
	}()
	if err = binary.Write(in, binary.LittleEndian, uint32(len(e.InitCore))); err != nil {
		return nil, err
	}
	if _, err = in.Write(e.InitCore); err != nil {
		return nil, err
	}
	if err = sendTaggedRegistry(in, registry); err != nil {
		return nil, err
	}
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, (1<<20)+2)
	var result *taggedSetup
	for scan.Scan() {
		line := scan.Text()
		if result != nil {
			return nil, errors.New("trailing native output")
		}
		switch {
		case strings.HasPrefix(line, "?"):
			err = sendTaggedAsset(in, c, line[1:])
		case strings.HasPrefix(line, "!"):
			result, err = parseTaggedSetup(line[1:], h, len(e.InitCore), registry)
		default:
			return nil, errors.New("unexpected tagged reader record")
		}
		if err != nil {
			return nil, err
		}
	}
	if err = scan.Err(); err != nil {
		return nil, err
	}
	if err = cmd.Wait(); err != nil {
		return nil, fmt.Errorf("native tagged reader: %w", err)
	}
	if result == nil {
		return nil, errors.New("missing native tagged setup")
	}
	return result, nil
}
