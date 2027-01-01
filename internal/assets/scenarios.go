package assets

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

type Scenario struct {
	Filename, Label, Path, Mod, ModFolder, Description, WorldSize string
	Random                                                        bool `json:",omitempty"`
	SHA256                                                        [32]byte
}

func ScenarioMod(path string) string {
	s := strings.TrimRight(strings.ReplaceAll(path, "\\", "/"), "/")
	if strings.EqualFold(s, "none") || s == "0" {
		return ""
	}
	if a, b, ok := strings.Cut(s, "/"); ok && strings.EqualFold(a, "Mods") {
		return b
	}
	return s
}

func scenarioWide(s string) string {
	out := make([]rune, len(s))
	for i := range len(s) {
		out[i] = rune(s[i])
	}
	return string(out)
}
func scenarioModFolder(raw string) string {
	if raw == "" || raw == "0" || strings.EqualFold(raw, "none") {
		return ""
	}
	if !strings.EqualFold(raw[:min(len(raw), 4)], "mods") && !strings.Contains(raw, ":") {
		raw = "Mods\\" + raw
	}
	if !strings.HasSuffix(raw, "\\") {
		raw += "\\"
	}
	return scenarioWide(strings.ReplaceAll(raw, "/", "\\"))
}

type scenarioRoot struct {
	parent *os.Root
	path   string
	mask   int
}

func folder(r *os.Root, name string) (*os.Root, error) {
	actual, err := storedPath(r, name)
	if err != nil {
		return nil, err
	}
	return r.OpenRoot(actual)
}

func WindowsEntries(root *os.Root) ([]fs.DirEntry, error) {
	files, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	sortWindowsEntries(files)
	return files, nil
}

func sortWindowsEntries(files []fs.DirEntry) {

	wide := func(s string) []uint16 { return utf16.Encode([]rune(strings.Map(unicode.ToUpper, s))) }
	slices.SortStableFunc(files, func(a, b fs.DirEntry) int {
		if c := slices.Compare(wide(a.Name()), wide(b.Name())); c != 0 {
			return c
		}
		return strings.Compare(a.Name(), b.Name())
	})
}

func scenarioField(data []byte, key string, word bool) string {
	at := bytes.Index(data, []byte(key))
	if at < 0 {
		return ""
	}
	value := data[at+len(key):]
	if end := bytes.IndexByte(value, '\n'); end >= 0 {
		value = value[:end]
	}
	if word {
		if end := bytes.IndexByte(value, ' '); end >= 0 {
			value = value[:end]
		}
	}
	value = bytes.ReplaceAll(value, []byte{'\r'}, nil)

	if len(value) > 255 {
		return ""
	}
	return string(value)
}

type scenarioScope uint8

const (
	scenarioPicker scenarioScope = iota
	scenarioStaging
	scenarioContent
)

func ListScenarios(civ4Root, personal, activeMod string) ([]Scenario, error) {
	return listScenarios(civ4Root, personal, activeMod, scenarioPicker)
}

func ListStagingScenarios(civ4Root, personal, activeMod string) ([]Scenario, error) {
	return listScenarios(civ4Root, personal, activeMod, scenarioStaging)
}

func ListExpansionContent(civ4Root, personal, activeMod string) ([]Scenario, error) {
	return listScenarios(civ4Root, personal, activeMod, scenarioContent)
}

type modFolder struct {
	name string
	root *os.Root
	path string
}

type modFolders struct {
	machine, user *os.Root
	dirs          []modFolder
	installed     map[string]modFolder
}

func (m *modFolders) close() {
	if m.user != nil {
		m.user.Close()
	}
	m.machine.Close()
}

func openModFolders(civ4Root, personal string) (_ *modFolders, err error) {
	civ4Root, err = filepath.Abs(civ4Root)
	if err != nil {
		return nil, err
	}
	machine, err := os.OpenRoot(civ4Root)
	if err != nil {
		return nil, err
	}
	m := &modFolders{machine: machine}
	defer func() {
		if err != nil {
			m.close()
		}
	}()
	var user *os.Root
	if personal != "" {
		personal, err = filepath.Abs(personal)
		if err != nil {
			return nil, err
		}
		user, err = os.OpenRoot(personal)
		if err != nil {
			return nil, err
		}
		m.user = user
	}
	var dirs []modFolder
	installed := map[string]modFolder{}
	addMods := func(r *os.Root, path string) error {
		sub, e := folder(r, path)
		if errors.Is(e, fs.ErrNotExist) {
			return nil
		}
		if e != nil {
			return e
		}
		defer sub.Close()
		entries, e := WindowsEntries(sub)
		if e != nil {
			return e
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "\\:") {
				continue
			}
			only, err := libraryOnlyMod(sub, name)
			if err != nil {
				return err
			}
			if only {
				continue
			}
			m := modFolder{name, r, filepath.Join(path, name)}
			dirs = append(dirs, m)
			k := strings.ToLower(name)

			if _, ok := installed[k]; !ok || r == user {
				installed[k] = m
			}
		}
		return nil
	}
	if err = addMods(machine, "Beyond the Sword/Mods"); err != nil {
		return nil, err
	}
	if user != nil {
		if err = addMods(user, "Mods"); err != nil {
			return nil, err
		}
	}

	m.dirs, m.installed = dirs, installed
	return m, nil
}

func ListMods(civ4Root, personal string) ([]string, error) {
	m, err := openModFolders(civ4Root, personal)
	if err != nil {
		return nil, err
	}
	defer m.close()
	return m.names(), nil
}

func (m *modFolders) names() []string {
	names := make([]string, 0, len(m.installed))
	seen := make(map[string]bool, len(m.installed))
	for _, dir := range m.dirs {
		key := strings.ToLower(dir.name)
		if !seen[key] {
			names = append(names, dir.name)
			seen[key] = true
		}
	}
	return names
}

func listScenarios(civ4Root, personal, activeMod string, scope scenarioScope) (rows []Scenario, err error) {
	content := scope == scenarioContent
	m, err := openModFolders(civ4Root, personal)
	if err != nil {
		return nil, err
	}
	defer m.close()
	machine, user, dirs, installed := m.machine, m.user, m.dirs, m.installed
	var roots []scenarioRoot
	if !content {
		common := 7
		if activeMod != "" {
			mod, ok := installed[strings.ToLower(activeMod)]
			if !ok {
				return nil, fs.ErrNotExist
			}
			for _, p := range []string{"PrivateMaps", "PublicMaps"} {
				roots = append(roots, scenarioRoot{mod.root, filepath.Join(mod.path, p), 7})
			}
			modRoot, e := folder(mod.root, mod.path)
			if e != nil {
				return nil, e
			}
			iniName, e := resolveCase(modRoot, mod.name+".ini")
			_ = modRoot.Close()
			var flags map[string]string
			if e == nil {
				flags, e = readINIGroup(filepath.Join(mod.root.Name(), mod.path, iniName), "config")
				if e != nil {
					return nil, e
				}
			} else if !isMissing(e) {
				return nil, e
			}
			common = 2
			if iniNumber(flags, "allowpublicmaps", 1) != 0 {
				common |= 1
			}
		}
		if user != nil {
			roots = append(roots, scenarioRoot{user, "PublicMaps", common})
		}
		for _, path := range []string{"PublicMaps", "Warlords/PublicMaps", "Beyond the Sword/PublicMaps"} {
			roots = append(roots, scenarioRoot{machine, path, common})
		}
	}
	if content || scope == scenarioPicker && activeMod == "" {
		for _, m := range dirs {
			roots = append(roots, scenarioRoot{m.root, filepath.Join(m.path, "PublicMaps"), 7})
		}
	}
	if !content && user != nil {
		roots = append(roots, scenarioRoot{user, "Saves/WorldBuilder", 7})
	}
	seen := map[string]bool{}
	for _, src := range roots {
		r, e := folder(src.parent, src.path)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, e
		}
		e = func() error {
			defer r.Close()
			files, e := WindowsEntries(r)
			if e != nil {
				return e
			}
			for _, entry := range files {
				f := entry.Name()
				if !entry.Type().IsRegular() || !IsWorldBuilder(f) || seen[f] || strings.HasPrefix(f, ".") || strings.ContainsAny(f, "\\:") {
					continue
				}
				raw, e := fs.ReadFile(r.FS(), f)
				if e != nil {
					return e
				}
				header := raw
				if n := bytes.IndexByte(raw, 0); n >= 0 {
					header = raw[:n]
				}
				rawMod := scenarioField(header, "ModPath=", false)
				required := ScenarioMod(rawMod)
				random := iniNonzero(scenarioField(header, "Random=", false))
				if random && !content {
					continue
				}
				family := 1
				if required != "" {
					mod, ok := installed[strings.ToLower(required)]
					if !ok {
						continue
					}
					required = mod.name
					family = 4
					if strings.EqualFold(required, activeMod) {
						family = 2
					}
				}
				if src.mask&family == 0 {
					continue
				}
				label := f
				ext := filepath.Ext(f)
				switch ext {
				case ".CivBeyondSwordWBSave":
					label = strings.TrimSuffix(f, ext)
				case ".Civ4WorldBuilderSave":
					label = strings.TrimSuffix(f, ext) + " (Civ4)"
				case ".CivWarlordsWBSave":
					label = strings.TrimSuffix(f, ext) + " (Warlords)"
				}
				row := Scenario{Random: random, Filename: f, Label: label, Path: filepath.Join(r.Name(), f), Mod: required, ModFolder: scenarioModFolder(rawMod), Description: scenarioWide(scenarioField(header, "Description=", false)), WorldSize: scenarioWide(scenarioField(header, "world size=", true)), SHA256: sha256.Sum256(raw)}
				seen[f] = true
				rows = append(rows, row)
			}
			return nil
		}()
		if e != nil {
			return nil, e
		}
	}
	return rows, nil
}
