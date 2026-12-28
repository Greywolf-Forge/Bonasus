//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime/cgo"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/platform"
)

type fileTableCallbacks struct {
	Directory, Selected, Accept func(string)
	Computer                    func()
	Sort                        func(gfc.FileColumn)
}

const (
	fileFolderSelected = iota
	fileRowSelected
	fileFolderToggled
	fileRowAccepted
	fileSortClicked
)

type fileTableEvent struct {
	kind      int
	path      string
	directory string
	column    gfc.FileColumn
	collapsed bool
	onVolume  bool
}

type fileTableState struct {
	root           gfc.FolderRoot
	directory      string
	expanded       map[string]bool
	volumeExpanded map[string]bool
	scroll         [2][2]float32
}

func (t *fileTables) viewState() (fileTableState, error) {
	if t == nil || t.body == nil {
		return fileTableState{}, nil
	}
	if err := t.window.check(); err != nil {
		return fileTableState{}, err
	}
	s := scene{w: t.window}
	state := fileTableState{directory: t.dir, expanded: maps.Clone(t.expanded), volumeExpanded: maps.Clone(t.computer.expanded),
		scroll: [2][2]float32{s.fileTreeOffsets(t.folders), s.fileTreeOffsets(t.files)}}
	return state, s.err
}

type fileTables struct {
	root           gfc.FolderRoot
	window         *Window
	body, heads    *DialogTree
	priorScroll    *DialogTree
	folders, files nodeRef
	list           *gfc.FileList
	text           gfc.FileChooserText
	cb             fileTableCallbacks
	table, tree    theme.Style
	metrics        gfc.ChooserTables
	docks          [2]theme.TableMetrics
	rowHeight      [2]int
	fileBarWidth   int32
	background     nodeRef
	skins          [2]fileTableSkin
	icons          [3]cachedTexture
	items          map[nodeRef]string
	folderNodes
	computer    folderNodes
	volumes     []platform.Volume
	rootIcons   map[string]cachedTexture
	registry    *theme.Registry
	fileItems   []nodeRef
	dir         string
	folderNames []string
	quiet       bool
	pending     []fileTableEvent
	handle      cgo.Handle
	order       gfc.FileColumn
	ascending   bool
}

func (s *scene) newFileTables(parent nodeRef, bounds gfc.ChooserTables, text gfc.FileChooserText, registry *theme.Registry, styles theme.FileControlStyles, list *gfc.FileList, selected string, state fileTableState, cb fileTableCallbacks) (*fileTables, error) {
	if s.err != nil {
		return nil, s.err
	}
	if parent == nil || registry == nil || list == nil || (list.Directory == "" && !list.AtComputer) {
		return nil, errors.New("chooser tables need a directory, parent and active theme")
	}
	closed, open, file, err := registry.ChooserIcons()
	if err != nil {
		return nil, err
	}
	t := &fileTables{root: state.root, window: s.w, list: list, cb: cb, text: text, table: styles.Tables[1], tree: styles.Tables[0], docks: styles.TableMetrics, items: map[nodeRef]string{}, dir: state.directory, registry: registry,
		folderNodes: folderNodes{expanded: state.expanded}, computer: folderNodes{expanded: state.volumeExpanded}}

	for i, icon := range []theme.PanelLayer{closed, open, file} {
		t.icons[i], err = s.w.themeImage(icon)
		if err != nil {
			return nil, err
		}
	}
	t.body = &DialogTree{window: s.w, root: s.add(parent, "Control")}
	if s.err != nil {
		return nil, s.err
	}
	t.handle = cgo.NewHandle(t)
	sc := scene{w: s.w, tree: t.body}
	sc.set(t.body.root, "set_mouse_filter", 2)
	for i, style := range []theme.Style{t.tree, t.table} {
		folder := i == 0
		clip := sc.add(t.body.root, "Control")
		sc.set(clip, "set_mouse_filter", 2)
		sc.set(clip, "set_clip_contents", true)
		tree := sc.add(clip, "Tree")
		count := 3
		if folder {
			count = 1
			t.folders = tree
		} else {
			t.files = tree
		}
		sc.set(tree, "set_columns", count)
		sc.set(tree, "set_hide_root", true)
		sc.set(tree, "set_column_titles_visible", false)
		sc.set(tree, "set_select_mode", 1)
		sc.set(tree, "set_hide_folding", !folder)
		sc.set(tree, "set_h_scroll_enabled", folder)
		t.skins[i] = fileTableSkin{style: style, tree: tree, viewport: clip}
		face, e := style.FileTableFace()
		if e != nil {
			sc.err = e
			break
		}
		font, e := sc.w.titleFont(face)
		if e != nil {
			sc.err = e
			break
		}
		metric := t.docks[i]
		t.rowHeight[i] = max(metric.RowHeight, int(font.metrics.Height()))
		bars, e := style.TableScrollMetrics()
		if e != nil {
			sc.err = e
			break
		}
		if !folder {
			t.fileBarWidth = bars.Scroll[0]
		}
		sc.fileTreeFont(tree, &font.face)
		for key, val := range map[string]int{"item_margin": 24, "draw_guides": 0, "draw_relationship_lines": 0, "inner_item_margin_top": 0, "inner_item_margin_bottom": 0, "scrollbar_margin_left": 0, "scrollbar_margin_top": 0, "scrollbar_margin_bottom": 0, "scrollbar_margin_right": 0, "scrollbar_h_separation": 0, "scrollbar_v_separation": 0} {
			sc.set(tree, "add_theme_constant_override", key, val)
		}
		inset := 8
		if folder {
			inset = 2
		} else {
			sc.set(tree, "add_theme_constant_override", "icon_h_separation", 2)
		}
		sc.set(tree, "add_theme_constant_override", "inner_item_margin_left", inset)
		sc.set(tree, "add_theme_constant_override", "inner_item_margin_right", inset)
		sc.fileTreePanel(tree)

		sc.set(tree, "add_theme_constant_override", "v_separation", 0)
		gap := 0
		if folder {
			gap = 8
		}
		sc.set(tree, "add_theme_constant_override", "h_separation", gap)
		for i := 0; i < count; i++ {
			sc.set(tree, "set_column_clip_content", i, !folder)
		}
		if sc.err == nil {
			sc.mountTreeScroll(clip, tree, style, bars, int32(t.rowHeight[i]))
		}
		if folder {
			sc.fileTreeSignal(tree, "item_selected", fileFolderSelected, t.handle)
			sc.fileTreeSignal(tree, "item_collapsed", fileFolderToggled, t.handle)
		} else {
			sc.fileTreeSignal(tree, "item_selected", fileRowSelected, t.handle)
			sc.fileTreeSignal(tree, "item_activated", fileRowAccepted, t.handle)
		}
	}
	if sc.err == nil {
		sc.err = t.Refresh(bounds, selected)
	}
	if sc.err == nil {
		for i, tree := range []nodeRef{t.folders, t.files} {

			root := sc.borrowedNode(tree, "get_root")
			sc.set(tree, "scroll_to_item", root, false)

			if state.directory != list.Directory {
				continue
			}

			for axis, bar := range t.body.menuScrolls[i].client.bars {
				sc.set(bar, "set_value", float64(state.scroll[i][axis]))
			}
		}
	}
	if sc.err != nil {
		return nil, errors.Join(sc.err, t.Close())
	}
	t.priorScroll, s.w.menuScrollOwner = s.w.menuScrollOwner, t.body
	return t, nil
}

func (t *fileTables) selectedFile() (string, error) {
	if t == nil || t.body == nil {
		return "", nil
	}
	if err := t.window.check(); err != nil {
		return "", err
	}
	sc := scene{w: t.window}
	_, selected, err := sc.fileTreeRow(t.files)
	if err != nil || !selected {
		return "", err
	}
	item := sc.borrowedNode(t.files, "get_selected")
	if sc.err != nil {
		return "", sc.err
	}
	name, ok := t.items[item]
	if !ok {
		return "", errors.New("selected file item is not owned by this table")
	}
	return name, nil
}

func (t *fileTables) Close() error {
	if t == nil || t.body == nil {
		return nil
	}
	if err := t.window.check(); err != nil {
		return err
	}
	t.quiet = true
	if err := t.heads.Close(); err != nil {
		return err
	}
	if err := t.body.releaseMenuScrolls(t.priorScroll); err != nil {
		return err
	}
	if err := t.body.Close(); err != nil {
		return err
	}
	t.body, t.heads = nil, nil
	t.handle.Delete()
	t.pending = nil
	return nil
}

func (t *fileTables) Refresh(bounds gfc.ChooserTables, selected string) error {
	if t == nil || t.body == nil {
		return errors.New("closed file tables")
	}
	if err := t.window.check(); err != nil {
		return err
	}
	t.quiet = true
	defer func() { t.quiet = false }()

	width := int32(0)
	if bounds.FileViewport.Height > 0 && len(t.list.Files) > int((bounds.FileViewport.Height-1)/int32(t.rowHeight[1])) {
		width = t.fileBarWidth
	}
	if bounds.FileViewport.Width != bounds.FileBody.Width-width {
		panel := bounds.Folders
		panel.Width += bounds.Divider.Width + bounds.Files.Width
		var err error
		bounds, err = gfc.ChooserSplitTables(panel, bounds.Folders.Width, bounds.Divider.Width, width, t.docks)
		if err != nil {
			return err
		}
	}
	sc := scene{w: t.window, tree: t.body}
	if t.background == nil || t.metrics != bounds {
		if err := t.paintTableBackground(&sc, bounds); err != nil {
			return err
		}
	}
	if t.heads == nil || t.metrics != bounds || t.order != t.list.Column || t.ascending != t.list.Ascending {
		if err := t.refreshHeaders(bounds); err != nil {
			return err
		}
	}
	t.metrics, t.order, t.ascending = bounds, t.list.Column, t.list.Ascending

	sc.place(t.folders, gfc.Rect{Width: bounds.FolderViewport.Width, Height: bounds.FolderViewport.Height})
	sc.place(t.files, gfc.Rect{Width: bounds.FileBody.Width, Height: bounds.FileBody.Height})
	for i, col := range bounds.FileHeaders {
		sc.set(t.files, "set_column_expand", i, false)
		sc.set(t.files, "set_column_custom_minimum_width", i, col.Width)
	}
	for _, item := range t.fileItems {
		delete(t.items, item)
	}
	t.fileItems = t.fileItems[:0]
	sc.set(t.files, "clear")
	root := sc.fileTreeItem(t.files, nil)
	for _, f := range t.list.Files {
		item := sc.fileTreeItem(t.files, root)
		if sc.err != nil {
			return sc.err
		}
		t.items[item] = f.Name
		t.fileItems = append(t.fileItems, item)
		sc.set(item, "set_custom_minimum_height", t.rowHeight[1])
		for col, text := range []string{f.Name, f.SizeText(), f.ModifiedText()} {
			sc.set(item, "set_text", col, text)
		}
		sc.set(item, "set_text_alignment", 1, 2)
		sc.fileTreeIcon(item, t.icons[2])
		if f.Name == selected {
			sc.set(item, "select", 0)
		}
	}
	if sc.err != nil {
		return sc.err
	}
	if t.directories == nil || t.dir != t.list.Directory || !slices.Equal(t.folderNames, t.list.Folders) {
		if err := t.refreshFolders(&sc); err != nil {
			return err
		}
		t.dir = t.list.Directory
		t.folderNames = slices.Clone(t.list.Folders)
	}
	return sc.err
}

func (t *fileTables) refreshHeaders(bounds gfc.ChooserTables) error {

	sc := scene{w: t.window}
	heads := &DialogTree{window: t.window, root: sc.add(t.body.root, "Control")}
	sc.tree = heads
	if sc.err != nil {
		return sc.err
	}
	sc.set(heads.root, "set_mouse_filter", 2)
	captions := []string{t.text.Folder, t.text.Name, t.text.Size, t.text.Modified}
	rects := [4]gfc.Rect{bounds.FolderHeader, bounds.FileHeaders[0], bounds.FileHeaders[1], bounds.FileHeaders[2]}
	build := func() error {
		for i, name := range captions {
			rect := rects[i]
			table := t.table
			if i == 0 {
				table = t.tree
			}
			sorted := i > 0 && gfc.FileColumn(i-1) == t.list.Column
			style, err := table.TableHeaderButton(sorted, t.list.Ascending)
			if err != nil {
				return err
			}
			b := sc.add(heads.root, "Button")
			sc.set(b, "set_flat", true)
			sc.set(b, "set_clip_contents", true)
			sc.place(b, rect)
			if i == 0 {
				sc.set(b, "set_mouse_filter", 2)
				sc.set(b, "set_focus_mode", 0)
			} else {
				col := gfc.FileColumn(i - 1)
				token := cgo.NewHandle(func(string) {
					t.pending = append(t.pending, fileTableEvent{kind: fileSortClicked, column: col, directory: t.dir})
				})
				heads.textSignals = append(heads.textSignals, token)
				sc.listenText(b, "pressed", false, token)
			}
			if err := sc.drawTableHeader(b, style, name, i == 2, "FileChooser", &heads.report); err != nil {
				return err
			}
			if sc.err != nil {
				return sc.err
			}
		}
		return sc.fileTablePaint()
	}
	if err := build(); err != nil {
		return errors.Join(err, heads.Close())
	}
	if err := t.heads.Close(); err != nil {
		return errors.Join(err, heads.Close())
	}
	t.heads = heads
	return nil
}

type folderNodes struct {
	directories, previews map[string]nodeRef
	expanded              map[string]bool
}

func (f *folderNodes) reset(items map[nodeRef]string) {
	for _, node := range f.directories {
		delete(items, node)
	}
	f.directories = make(map[string]nodeRef)
	f.previews = make(map[string]nodeRef)
	if f.expanded == nil {
		f.expanded = make(map[string]bool)
	}
}

func (t *fileTables) refreshFolders(sc *scene) error {
	dir := t.list.Directory
	visible := t.computer.directories[dir] != nil
	t.folderNodes.reset(t.items)
	t.computer.reset(t.items)
	sc.set(t.folders, "clear")
	hidden := sc.fileTreeItem(t.folders, nil)
	user := string(t.root)
	userTree := user != "" && filepath.Dir(user) != user
	active := &t.folderNodes
	top := user
	external := false
	if t.list.AtComputer {
		if !userTree || dir != "" {
			return errors.New("invalid computer view")
		}
		active = &t.computer
	} else {
		if !filepath.IsAbs(dir) {
			return fmt.Errorf("chooser directory is not absolute: %q", dir)
		}
		branch := t.root.Branch(dir)
		top = branch[len(branch)-1]
		external = userTree && filepath.Dir(top) == top
		if external {
			active = &t.computer
		}
		if t.dir != dir {
			for _, at := range branch {

				if at != dir || !external || !visible {
					active.expanded[at] = true
				}
			}
			if external {
				t.computer.expanded[""] = true
			}
		}
	}

	if !external && !t.list.AtComputer {
		label := filepath.Base(top)
		if filepath.Dir(top) == top {
			label = top
		}
		if err := t.addFolder(sc, &t.folderNodes, hidden, top, label); err != nil {
			return err
		}
	} else if info, err := os.Stat(user); err == nil && info.IsDir() {
		if err := t.addFolder(sc, &t.folderNodes, hidden, user, filepath.Base(user)); err != nil {
			return err
		}
	}
	if userTree {
		if err := t.addComputer(sc, hidden, top, external); err != nil {
			return err
		}
	}
	if selected := active.directories[dir]; selected != nil {
		sc.set(selected, "select", 0)
		sc.set(t.folders, "scroll_to_item", selected, false)
	}
	return sc.err
}

func (t *fileTables) addComputer(sc *scene, parent nodeRef, top string, external bool) error {
	volumes, err := platform.Volumes()
	if err != nil {
		return err
	}
	var roots []platform.Volume
	matched := false
	for _, v := range volumes {
		if external && sameVolume(v.Root, top) {
			v.Root = top
			matched = true
		}
		roots = append(roots, v)
	}
	if external && !matched {

		roots = append(roots, platform.Volume{Root: top, Kind: platform.VolumeNetwork})
	}
	if len(roots) == 0 {
		if t.list.AtComputer {
			return errors.New("no drives available")
		}
		return nil
	}
	t.volumes = roots
	t.rootIcons = make(map[string]cachedTexture, len(roots)+1)
	load := func(path, kind string) error {
		layer, err := t.registry.ChooserIcon(kind)
		if err != nil {
			return err
		}
		t.rootIcons[path], err = t.window.themeImage(layer)
		return err
	}
	if err := load("", "Computer"); err != nil {
		return err
	}
	keys := [...]string{
		platform.VolumeLocal: "Drive_Fixed", platform.VolumeNetwork: "Drive_Network",
		platform.VolumeOptical: "Drive_Optical", platform.VolumeRemovable: "Drive_Removable",
	}
	for _, v := range roots {
		if err := load(v.Root, keys[v.Kind]); err != nil {
			return err
		}
	}
	return t.addFolder(sc, &t.computer, parent, "", computerLabel)
}

func sameVolume(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel == "."
}

func (t *fileTables) folderIcon(tree *folderNodes, path string) cachedTexture {
	if icon, ok := t.rootIcons[path]; tree == &t.computer && ok {
		return icon
	}
	if tree.expanded[path] {
		return t.icons[1]
	}
	return t.icons[0]
}

func (t *fileTables) addFolder(sc *scene, tree *folderNodes, parent nodeRef, path, name string) error {
	n := sc.fileTreeItem(t.folders, parent)
	if sc.err != nil {
		return sc.err
	}
	tree.directories[path] = n
	t.items[n] = path
	sc.set(n, "set_text", 0, name)
	sc.set(n, "set_text_overrun_behavior", 0, 0)
	sc.set(n, "set_custom_minimum_height", t.rowHeight[0])
	sc.fileTreeIcon(n, t.folderIcon(tree, path))
	if tree.expanded[path] {
		return t.populateFolder(sc, tree, n, path)
	}

	var first string
	icon := t.icons[0]
	if path == "" {
		first = t.root.Shown(t.volumes[0].Root)
		icon = t.rootIcons[t.volumes[0].Root]
	} else if path == t.list.Directory {

		if len(t.list.Folders) == 0 {
			return sc.err
		}
		first = t.list.Folders[0]
	} else {

		if tree == &t.computer && filepath.Dir(path) == path {
			for _, v := range t.volumes {
				if path == v.Root && v.Kind != platform.VolumeLocal {
					return sc.err
				}
			}
		}
		children, err := fileFolderNames(path, true)
		if err != nil || len(children) == 0 {
			return sc.err
		}
		first = children[0]
	}
	preview := sc.fileTreeItem(t.folders, n)
	sc.set(preview, "set_text", 0, first)
	sc.set(preview, "set_selectable", 0, false)
	sc.set(preview, "set_custom_minimum_height", t.rowHeight[0])
	sc.fileTreeIcon(preview, icon)
	sc.set(n, "set_collapsed", true)
	tree.previews[path] = preview
	return sc.err
}

func (t *fileTables) populateFolder(sc *scene, tree *folderNodes, n nodeRef, path string) error {
	if path == "" {
		if old := tree.previews[path]; old != nil {
			sc.set(old, "free")
			delete(tree.previews, path)
		}
		for _, v := range t.volumes {
			if err := t.addFolder(sc, tree, n, v.Root, t.root.Shown(v.Root)); err != nil {
				return err
			}
		}
		return sc.err
	}
	folders := t.list.Folders
	if path != t.list.Directory {
		var err error
		folders, err = fileFolderNames(path, false)
		if err != nil {
			if errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
	}
	if old := tree.previews[path]; old != nil {
		sc.set(old, "free")
		delete(tree.previews, path)
	}
	for _, name := range folders {
		if err := t.addFolder(sc, tree, n, filepath.Join(path, name), name); err != nil {
			return err
		}
	}
	return sc.err
}

func (t *fileTables) selectFolder(e fileTableEvent) {
	if e.path == t.dir {
		return
	}
	if e.path != "" {
		if t.cb.Directory != nil {
			t.cb.Directory(e.path)
		}
	} else if e.onVolume && t.cb.Computer != nil {
		t.cb.Computer()
	}
}

func (t *fileTables) Poll() error {
	if t == nil || t.body == nil {
		return nil
	}
	if err := t.window.check(); err != nil {
		return err
	}
	events := t.pending
	t.pending = nil
	for _, e := range events {
		if t.body == nil {
			return nil
		}
		if (e.kind == fileRowSelected || e.kind == fileRowAccepted || e.kind == fileSortClicked) && e.directory != t.dir {
			if worldLoadTraceEnabled && e.kind == fileRowAccepted {
				observeWorldLoad("Window", "activation-stale-directory", map[string]any{"Path": e.path, "Directory": e.directory, "CurrentDirectory": t.dir})
			}
			continue
		}
		switch e.kind {
		case fileFolderSelected:
			t.selectFolder(e)
		case fileRowSelected:
			if t.cb.Selected != nil {
				t.cb.Selected(e.path)
			}
		case fileRowAccepted:
			if worldLoadTraceEnabled {
				observeWorldLoad("Window", "activation-polled", map[string]any{"Path": e.path, "Directory": e.directory, "CurrentDirectory": t.dir, "HasAccept": t.cb.Accept != nil})
			}
			if t.cb.Accept != nil {
				t.cb.Accept(e.path)
			}
		case fileSortClicked:
			if t.cb.Sort != nil {
				t.cb.Sort(e.column)
			}
		case fileFolderToggled:
			tree := &t.folderNodes
			if e.onVolume {
				tree = &t.computer
			}
			n := tree.directories[e.path]
			if n == nil {
				continue
			}
			sc := scene{w: t.window, tree: t.body}
			t.quiet = true
			tree.expanded[e.path] = !e.collapsed
			sc.fileTreeIcon(n, t.folderIcon(tree, e.path))
			if !e.collapsed && tree.previews[e.path] != nil {
				sc.err = errors.Join(sc.err, t.populateFolder(&sc, tree, n, e.path))
			}
			t.quiet = false
			if sc.err != nil {
				return sc.err
			}
			if e.onVolume {
				t.selectFolder(e)
			}
		}
	}
	if t.heads == nil {
		return nil
	}
	if t.body.inputError != nil {
		return t.body.inputError
	}
	for _, v := range t.body.menuScrolls {
		if err := v.client.refreshTreeScroll(); err != nil {
			return err
		}
	}
	sc := scene{w: t.window, tree: t.heads}
	if err := t.paintSelectedRows(&sc); err != nil {
		return err
	}
	return sc.fileTablePaint()
}

func (t *fileTables) FileBounds(name string) ([4]float32, error) {
	if t == nil || t.body == nil {
		return [4]float32{}, nil
	}
	if err := t.window.check(); err != nil {
		return [4]float32{}, err
	}
	for _, node := range t.fileItems {
		if t.items[node] != name {
			continue
		}
		s := scene{w: t.window}
		bounds := s.observedRect(t.files)
		if s.err != nil {
			return [4]float32{}, s.err
		}
		row, ok, err := s.fileTreeArea(t.files, node)
		if err != nil || !ok {
			return [4]float32{}, err
		}
		left, top := max(float32(0), row[0]), max(float32(0), row[1])
		right, bottom := min(bounds[2], float32(t.metrics.FileViewport.Width), row[0]+row[2]), min(bounds[3], row[1]+row[3])
		if right <= left || bottom <= top {
			return [4]float32{}, nil
		}
		return [4]float32{bounds[0] + left, bounds[1] + top, right - left, bottom - top}, nil
	}
	return [4]float32{}, nil
}
func (t *fileTables) FirstFileBounds() ([4]float32, error) {
	if t == nil || len(t.fileItems) == 0 {
		return [4]float32{}, nil
	}
	return t.FileBounds(t.items[t.fileItems[0]])
}

func fileFolderNames(path string, firstOnly bool) (out []string, err error) {
	d, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, d.Close()) }()
	for {
		entries, readErr := d.ReadDir(32)
		for _, entry := range entries {
			isDir := entry.IsDir()
			if entry.Type()&fs.ModeSymlink != 0 {
				target, e := os.Stat(filepath.Join(path, entry.Name()))
				if errors.Is(e, fs.ErrNotExist) || errors.Is(e, fs.ErrPermission) {
					continue
				}
				if e != nil {
					return nil, e
				}
				isDir = target.IsDir()
			}
			if isDir {
				out = append(out, entry.Name())
				if firstOnly {
					return out, nil
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			gfc.SortFolders(out)
			return out, nil
		}
		if readErr != nil {
			return nil, readErr
		}
	}
}
