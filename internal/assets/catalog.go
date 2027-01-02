package assets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
)

type Source struct {
	Layer        string
	Path         string
	Archive      string
	Offset, Size int64
	Overlay      bool `json:"-"`
}

func (l *layer) overlay() bool {
	return l.scope != "" || strings.HasPrefix(l.retailRoot, `mods\`)
}

type packed struct {
	Source
	time uint64
	file os.FileInfo
}

type layer struct {
	name         string
	root         *os.Root
	packs        map[string]packed
	scope        string
	resource     *os.Root
	retailRoot   string
	archives     []catalogArchive
	fresh        []string
	winners      map[uint32]catalogOwner
	textureNames map[string][]string
	folderModels map[string][]string
	modelsBySize map[int64][]string
	contributing []int
	indexReady   bool
	indirect     bool
}

type Catalog struct {
	cameraFOV                         int32
	windowScroll                      bool
	fullscreen                        string
	applicationINI                    string
	installationDirectory             string
	modAssetsDirectory                string
	assetTheme                        *assetTheme
	applicationExecutable             string
	documentsDirectory                string
	personalDirectory                 string
	screenWidth, screenHeight         int32
	menuDefaults                      StartPreferences
	language                          int32
	effects                           *os.Root
	effectLibrary                     *EffectLibrary
	minimapLinear                     bool
	cutTrees                          bool
	audioDisabled, unitPagingDisabled bool
	autoInterval, maxAutoSaves        int32
	maxTurns                          int32
	noTechSplash, noIntroMovie        bool
	noEventMessages                   bool
	scriptErrorPopups                 bool
	endSlides, popSlides              bool
	hideMovieBackground               bool
	bandwidth                         string
	modName                           string
	personalMod                       string
	installedSettings                 bool
	userProfile                       string
	mu                                sync.RWMutex
	layers                            []layer
	modelSpellings                    map[string]string
	mapRoots                          []mapRoot
	modules                           map[string]pythonModule
	hideCommonMaps, singlePlayerOnly  bool
	noCustomScenario                  bool
	closed                            bool
	modular                           bool
}

func (c *Catalog) MinimapLinear() bool { return c != nil && c.minimapLinear }

func (c *Catalog) CutTrees() bool { return c != nil && c.cutTrees }

func (c *Catalog) ModName() string { return c.modName }

func (c *Catalog) ModAssetsDirectory() string { return c.modAssetsDirectory }

func (c *Catalog) InstalledModSettings() bool { return c.installedSettings }

func (c *Catalog) SinglePlayerOnly() bool { return c.singlePlayerOnly }

func (c *Catalog) AllowsCustomScenario() bool { return !c.noCustomScenario }

var ErrAmbiguous = errors.New("ambiguous asset path")

func MountInstallation(civ4Root, modName string) (*Catalog, error) {
	return MountProfile(civ4Root, modName, "")
}

func MountProfile(civ4Root, modName, gameINI string) (*Catalog, error) {
	return MountSinglePlayer(civ4Root, modName, gameINI, UserAssets{})
}

type UserAssets struct {
	PersonalDirectory  string
	DocumentsDirectory string
	Directory          string
	PublicMaps         string
	WindowsRoot        string
	LockMods           bool
}

func MountSinglePlayer(civ4Root, modName, gameINI string, user UserAssets) (*Catalog, error) {
	if civ4Root == "" {
		return nil, errors.New("missing Civilization IV installation directory")
	}

	if !utf8.ValidString(civ4Root) || !utf8.ValidString(modName) ||
		!utf8.ValidString(user.PersonalDirectory) || !utf8.ValidString(gameINI) {
		return nil, errors.New("installation, profile and mod paths must be UTF-8")
	}
	if modName != "" && (modName == "." || modName == ".." || strings.ContainsAny(modName, "/\\:\x00")) {
		return nil, fmt.Errorf("invalid BTS mod directory %q", modName)
	}
	documents := user.DocumentsDirectory
	if documents != "" {
		if strings.IndexByte(documents, 0) >= 0 || !utf8.ValidString(documents) {
			return nil, errors.New("Documents directory must be UTF-8 without NUL")
		}
		var err error
		documents, err = filepath.Abs(documents)
		if err != nil {
			return nil, fmt.Errorf("Documents directory: %w", err)
		}
		info, err := os.Stat(documents)
		if err != nil {
			return nil, fmt.Errorf("Documents directory: %w", err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("Documents path %q is not a directory", documents)
		}
	}
	installation, err := os.OpenRoot(civ4Root)
	if err != nil {
		return nil, err
	}
	defer installation.Close()
	directory, err := filepath.Abs(installation.Name())
	if err != nil {
		return nil, err
	}
	if gameINI == "" && user.PersonalDirectory != "" {
		gameINI, err = optionalProfilePath(user.PersonalDirectory, "CivilizationIV.ini")
		if err != nil {
			return nil, err
		}
	}
	game, err := readINIGroup(gameINI, "game")
	if err != nil {
		return nil, err
	}
	config, err := readINIGroup(gameINI, "config")
	if err != nil {
		return nil, err
	}
	debug, err := readINIGroup(gameINI, "debug")
	if err != nil {
		return nil, err
	}
	var active *os.Root
	var personalMod string
	if modName != "" {
		if user.PersonalDirectory != "" {
			personal, e := os.OpenRoot(user.PersonalDirectory)
			if e != nil && !isMissing(e) {
				return nil, e
			}
			if e == nil {
				active, err = installedModFolder(personal, path.Join("Mods", modName))
				personal.Close()
			}
			if err != nil && !isMissing(err) {
				return nil, err
			}
			if active != nil {

				personalMod, err = filepath.Abs(active.Name())
				if err != nil {
					active.Close()
					return nil, err
				}
			}
		}
		if active == nil {
			active, err = installedModFolder(installation, path.Join("Beyond the Sword", "Mods", modName))
		}
		if err != nil {
			return nil, fmt.Errorf("mount mod %s: %w", modName, err)
		}
		defer active.Close()
	}
	flags, err := profileFlags(active, modName, game)
	if err != nil {
		return nil, err
	}
	cat := &Catalog{maxTurns: iniNumber(game, "maxturns", 0), autoInterval: iniNumber(config, "autosaveinterval", 4), maxAutoSaves: iniNumber(config, "maxautosaves", 5), noTechSplash: iniNonzero(config["notechsplash"]), bandwidth: asciiFold(strings.TrimSpace(config["bandwidth"])), modName: modName, modular: flags.modular}

	cat.scriptErrorPopups = iniNumber(config, "hidepythonexceptions", 1) == 0
	cat.noEventMessages = iniNonzero(config["noeventmessages"])
	cat.hideCommonMaps, cat.singlePlayerOnly = flags.hideCommonMaps, flags.singlePlayerOnly
	cat.noCustomScenario = flags.noCustomScenario
	cat.screenWidth, cat.screenHeight = iniNumber(debug, "screenwidth", 0), iniNumber(debug, "screenheight", 0)
	cat.userProfile = strings.TrimSpace(config["userprofile"])
	cat.fullscreen = config["fullscreen"]
	cat.installationDirectory = directory
	cat.applicationINI = gameINI
	cat.documentsDirectory = documents
	if user.PersonalDirectory != "" {
		if cat.personalDirectory, err = filepath.Abs(user.PersonalDirectory); err != nil {
			return nil, err
		}
	}
	cat.personalMod = personalMod
	if active != nil && personalMod == "" {
		cat.installedSettings, err = needsSettingsProfile(active)
		if err != nil {
			return nil, err
		}
	}
	cat.menuDefaults = startPreferences(game, config)
	if flags.forceGameOptions {
		cat.menuDefaults.OptionBits = "EMPTY"
	}
	cat.cameraFOV = iniInt32(config["field_of_view"])
	cat.windowScroll = iniNumber(config, "mousescrolling", 0) != 0
	cat.endSlides = iniNonzero(config["endslides"])
	cat.popSlides = iniNonzero(config["popslides"])
	cat.noIntroMovie = iniNonzero(config["nointromovie"])
	cat.hideMovieBackground = iniNonzero(config["hidemoviebackground"])
	cat.language = iniNumber(config, "language", 0)
	cat.minimapLinear = iniNumber(config, "minimaptrilinearfilter", 1) != 0
	cat.cutTrees = iniNumber(config, "cuttrees", 1) != 0
	cat.unitPagingDisabled = iniNumber(config, "dynamicunitpaging", 1) == 0
	cat.audioDisabled = iniNumber(config, "audioenable", 1) == 0
	dirs := []struct{ name, root string }{{"Base", "Assets"}, {"Warlords", "Warlords/Assets"}, {"BTS", "Beyond the Sword/Assets"}}
	if modName != "" {
		dirs = append(dirs, struct{ name, root string }{modName, "Assets"})
	}
	retailRoots := []string{`..\assets\`, `..\warlords\assets\`, `assets\`, `mods\` + asciiFold(modName) + `\assets\`}
	for index, dir := range dirs {
		owner := installation
		if index == 3 {
			owner = active
		}
		layerPath, err := storedPath(owner, dir.root)
		if err != nil {
			cat.Close()
			return nil, fmt.Errorf("mount %s: %w", dir.name, err)
		}
		root, err := owner.OpenRoot(layerPath)
		if err != nil {
			cat.Close()
			return nil, fmt.Errorf("mount %s: %w", dir.name, err)
		}
		cat.layers = append(cat.layers, layer{name: dir.name, root: root, retailRoot: retailRoots[index], packs: make(map[string]packed)})
		if owner == active {
			cat.modAssetsDirectory, err = filepath.Abs(root.Name())
			if err != nil {
				cat.Close()
				return nil, err
			}
		}
		if err = cat.layers[len(cat.layers)-1].mountResource(owner, path.Dir(layerPath)); err != nil {
			cat.Close()
			return nil, fmt.Errorf("mount %s Resource: %w", dir.name, err)
		}
		if err = cat.layers[len(cat.layers)-1].indexFiles(); err != nil {
			cat.Close()
			return nil, fmt.Errorf("mount %s: %w", dir.name, err)
		}
		if index == 2 {
			cat.applicationExecutable, err = resolveApplicationExecutable(installation, path.Dir(layerPath))
			if err != nil {
				cat.Close()
				return nil, err
			}
		}
		if index == 2 && !flags.noCustom && (user.Directory != "" || user.PersonalDirectory != "") {
			if err := cat.mountCustom(user, flags); err != nil {
				cat.Close()
				return nil, err
			}
		}
	}
	cat.effects, err = folder(installation, "Beyond the Sword/Shaders/FXO")
	if err != nil && !isMissing(err) {
		cat.Close()
		return nil, err
	}
	if err := cat.mountMaps(installation, active, modName, user); err != nil {
		cat.Close()
		return nil, err
	}
	return cat, nil
}

func (l *layer) scanRoot() string {
	if l.scope != "" {
		return l.scope
	}
	return "."
}

func (c *Catalog) mountCustom(user UserAssets, flags iniFlags) error {
	var outer *os.Root
	var err error
	if user.Directory != "" {
		outer, err = os.OpenRoot(user.Directory)
	} else {
		personal, e := os.OpenRoot(user.PersonalDirectory)
		if isMissing(e) {
			return nil
		}
		if e != nil {
			return e
		}
		defer personal.Close()
		outer, err = folder(personal, "CustomAssets")
		if isMissing(err) {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("CustomAssets: %w", err)
	}
	defer outer.Close()
	var categories []string
	if !flags.noArt {
		categories = append(categories, "Art", "Res", "Sounds")
	}
	if !user.LockMods {
		categories = append(categories, "XML", "Python")
	}
	for _, category := range categories {
		scope, err := resolveCase(outer, category)
		if isMissing(err) {
			continue
		}
		if err != nil {
			return err
		}
		info, err := outer.Stat(scope)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("CustomAssets/%s is not a directory", category)
		}

		root, err := outer.OpenRoot(".")
		if err != nil {
			return err
		}
		identity := ""
		if user.WindowsRoot != "" {
			identity = strings.TrimRight(enumName(user.WindowsRoot), "\\") + "\\"
		}
		c.layers = append(c.layers, layer{name: "CustomAssets", root: root, scope: scope, retailRoot: identity, packs: map[string]packed{}})
		if err := c.layers[len(c.layers)-1].indexFiles(); err != nil {
			return fmt.Errorf("mount CustomAssets/%s: %w", category, err)
		}
	}
	return nil
}

func (l *layer) indexFiles() error {
	var paths []string
	err := fs.WalkDir(l.root.FS(), l.scanRoot(), func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if asciiFold(path.Ext(name)) == ".fpk" && path.Dir(name) == l.scanRoot() {
			paths = append(paths, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(paths, func(i, j int) bool {
		a, b := asciiFold(paths[i]), asciiFold(paths[j])
		if a == b {
			return paths[i] < paths[j]
		}
		return a < b
	})
	for _, name := range paths {
		if err := l.addArchive(name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return l.indexSourceEntries()
}

func (c *Catalog) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	var err error
	if c.assetTheme != nil {
		err = c.assetTheme.root.Close()
		c.assetTheme = nil
	}
	if c.effects != nil {
		err = errors.Join(err, c.effects.Close())
		c.effects = nil
	}
	for _, l := range c.layers {
		err = errors.Join(err, l.root.Close())
		if l.resource != nil {
			err = errors.Join(err, l.resource.Close())
		}
	}
	for i := range c.mapRoots {
		err = errors.Join(err, c.mapRoots[i].root.Close())
	}
	c.mapRoots = nil
	c.modules = nil
	c.layers = nil
	return err
}

func (c *Catalog) Open(logical string) (io.ReadCloser, Source, error) {
	return c.OpenEncoded(logical, "")
}

func (c *Catalog) OpenEncoded(logical, archiveKey string) (io.ReadCloser, Source, error) {
	return c.openAsset(logical, archiveKey, allLayers)
}

func (c *Catalog) OpenInstallation(logical string) (io.ReadCloser, Source, error) {
	return c.openAsset(logical, "", installationLayers)
}

type assetLookup uint8

const (
	allLayers assetLookup = iota
	installationLayers
	mountedLayers
)

func (c *Catalog) OpenMountedAsset(logical string) (io.ReadCloser, Source, error) {
	return c.openAsset(logical, "", mountedLayers)
}

func (c *Catalog) MountedAssetExists(logical string) (bool, error) {
	file, _, err := c.OpenMountedAsset(logical)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if err = file.Close(); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Catalog) openAsset(logical, archiveKey string, mode assetLookup) (io.ReadCloser, Source, error) {
	name, err := cleanPath(logical)
	if err != nil {
		return nil, Source{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return nil, Source{}, fs.ErrClosed
	}
	key := asciiFold(name)
	var probe uint32
	indexed := mode == mountedLayers && !strings.Contains(name, "~") && utf8.RuneCountInString(name) == len(name)
	if indexed {
		probe = CatalogCRC(enumName(name))
	}
	packedKey := key
	if archiveKey != "" {
		original, e := cleanPath(archiveKey)
		if e != nil {
			return nil, Source{}, e
		}
		packedKey = asciiFold(original)
	}
	for i := len(c.layers) - 1; i >= 0; i-- {
		l := &c.layers[i]
		if mode == installationLayers && l.overlay() {
			continue
		}
		if l.scope != "" && !strings.HasPrefix(key, asciiFold(l.scope)+"/") {
			continue
		}

		if indexed && l.indexReady && !l.indirect {
			if owner, found := l.winners[probe]; !found || owner.archive >= 0 {
				if p, found := l.packs[packedKey]; found {
					return l.openPacked(p)
				}
				continue
			}
		}
		actual, err := resolveLooseAsset(l.root, name)
		var file *os.File
		if err == nil {
			file, err = l.root.OpenFile(actual, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		}
		if err == nil {
			info, e := file.Stat()
			if e != nil {
				file.Close()
				return nil, Source{}, e
			}
			if info.Mode().IsRegular() && uint32(info.Size()) != 0 {
				actual, err = looseSourcePath(l.root, file, actual)
				if err != nil {
					return nil, Source{}, errors.Join(err, file.Close())
				}
				return file, Source{Layer: l.name, Path: actual, Size: info.Size(), Overlay: l.overlay()}, nil
			}
			file.Close()
		} else if !isMissing(err) {
			return nil, Source{}, err
		}
		if p, found := l.packs[packedKey]; found {
			return l.openPacked(p)
		}
	}
	return nil, Source{}, &fs.PathError{Op: "resolve", Path: name, Err: fs.ErrNotExist}
}

type packedReader struct {
	*io.SectionReader
	io.Closer
}

func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func storedPath(root *os.Root, name string) (string, error) {
	name = path.Clean(filepath.ToSlash(name))
	if name == "." {
		return name, nil
	}
	dir := ""
	for _, part := range strings.Split(name, "/") {
		next, err := physicalComponent(root, dir, part, path.Join(dir, part))
		if err != nil {
			return "", err
		}
		dir = next
	}
	return dir, nil
}

func resolveCase(root *os.Root, name string) (string, error) {
	if _, err := root.Stat(name); err == nil || !isMissing(err) {
		return name, err
	}
	dir := "."
	for _, part := range strings.Split(name, "/") {
		next := path.Join(dir, part)
		if _, err := root.Stat(next); err == nil {
			dir = next
			continue
		} else if !isMissing(err) {
			return "", err
		}
		resolved, err := physicalChild(root, dir, part)
		if err != nil {
			return "", err
		}
		dir = resolved
	}
	return dir, nil
}

func physicalChild(root *os.Root, dir, part string) (string, error) {
	d, err := root.Open(dir)
	if err != nil {
		return "", err
	}
	names, err := d.Readdirnames(-1)
	d.Close()
	if err != nil {
		return "", err
	}
	return selectPhysicalChild(names, dir, part)
}

func selectPhysicalChild(names []string, dir, part string) (string, error) {
	match := ""
	key := asciiFold(part)
	for _, n := range names {
		if n == part {
			return path.Join(dir, n), nil
		}
	}
	for _, n := range names {
		if asciiFold(n) != key {
			continue
		}
		if match != "" {
			return "", fmt.Errorf("%w: %s under %s", ErrAmbiguous, part, dir)
		}
		match = n
	}
	if match == "" {
		return "", fs.ErrNotExist
	}
	return path.Join(dir, match), nil
}

func cleanPath(s string) (string, error) {
	p := strings.ReplaceAll(s, "\\", "/")
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, ":\x00") {
		return "", fmt.Errorf("invalid asset path %q", s)
	}
	p = path.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("asset path escapes or names root: %q", s)
	}
	return p, nil
}

func asciiFold(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

type pythonModule struct {
	layer     *layer
	key       uint32
	directory int
}

func (c *Catalog) indexPythonModules() error {
	dirs := make(map[string]int)
	modules := make(map[string]pythonModule)
	for i := len(c.layers) - 1; i >= 0; i-- {
		l := &c.layers[i]
		if l.scope != "" && asciiFold(l.scope) != "python" {
			continue
		}
		files, err := l.freshNames()
		if err != nil {
			return err
		}
		for _, name := range files {
			if !strings.HasPrefix(name, `python\`) || !strings.HasSuffix(name, ".py") || strings.HasPrefix(name, `python\system\`) {
				continue
			}
			at := strings.LastIndexByte(name, '\\') + 1
			dir, base := name[:at], name[at:len(name)-3]
			rank, seen := dirs[dir]
			if !seen {
				rank = len(dirs)
				dirs[dir] = rank
			}
			if previous, found := modules[base]; !found || previous.directory > rank {
				modules[base] = pythonModule{l, CatalogCRC(name), rank}
			}
		}
	}
	c.modules = modules
	return nil
}

func (c *Catalog) PythonModule(name string) (io.ReadCloser, Source, error) {
	if name == "" || strings.ContainsAny(name, "./\\:\x00") {
		return nil, Source{}, &fs.PathError{Op: "import", Path: name, Err: fs.ErrInvalid}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, Source{}, fs.ErrClosed
	}
	if c.modules == nil {
		if err := c.indexPythonModules(); err != nil {
			return nil, Source{}, err
		}
	}
	key := asciiFold(name)
	if mod, found := c.modules[key]; found {
		return mod.layer.openOwner(mod.layer.winners[mod.key])
	}
	if m, file := c.mapModule(key); m != nil {
		return openModule(m.root, file, Source{Layer: m.layer, Path: path.Join(m.directory, file)})
	}
	return nil, Source{}, &fs.PathError{Op: "import", Path: name, Err: fs.ErrNotExist}
}

func (c *Catalog) Bandwidth() string { return c.bandwidth }

func (c *Catalog) CameraFieldOfView() int32 { return c.cameraFOV }

func (c *Catalog) WindowMouseScrolling() bool { return c.windowScroll }

func (c *Catalog) HideMovieBackground() bool { return c != nil && c.hideMovieBackground }

func (c *Catalog) SlideshowOptions() (end, pop bool) { return c.endSlides, c.popSlides }

func (c *Catalog) NoIntroMovie() bool { return c != nil && c.noIntroMovie }

func (c *Catalog) ScriptErrorPopups() bool { return c != nil && c.scriptErrorPopups }

func (c *Catalog) NoTechSplash() bool { return c != nil && c.noTechSplash }

func (c *Catalog) NoEventMessages() bool { return c != nil && c.noEventMessages }
