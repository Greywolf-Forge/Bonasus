//go:build libgodot && linux && amd64 && cgo

package window

import (
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/silvestris"
)

type assetReadAhead struct {
	stop, done chan struct{}
}

func (work *assetReadAhead) warmProjectShaders(userDir string) {
	defer close(work.done)
	if !filepath.IsAbs(userDir) {
		return
	}
	root, err := os.OpenRoot(userDir)
	if err != nil {
		return
	}
	defer root.Close()
	work.adviseProjectShaders(root, 1024, 64<<20)
}

const canvasCacheDir = "shader_cache/CanvasShaderRD"
const forwardCacheDir = "shader_cache/SceneForwardClusteredShaderRD"

func (work *assetReadAhead) adviseProjectShaders(root *os.Root, entries int, remaining int64) int {
	if entries <= 0 || remaining <= 0 {
		return 0
	}
	type pending struct {
		name string
		size int64
	}
	var queue []pending

	for _, cacheDir := range []string{canvasCacheDir, forwardCacheDir} {
		if remaining == 0 || entries == 0 {
			break
		}
		family, err := openCacheDirectory(root, cacheDir)
		if err != nil {
			continue
		}
		versions, _ := family.ReadDir(16)
		family.Close()
		for _, version := range versions {
			if !version.IsDir() {
				continue
			}
			base := filepath.Join(cacheDir, version.Name())
			dir, err := openCacheDirectory(root, base)
			if err != nil {
				continue
			}
			files, _ := dir.ReadDir(entries)
			dir.Close()
			for _, file := range files {
				select {
				case <-work.stop:
					return len(queue)
				default:
				}
				if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".vulkan.cache") {
					continue
				}
				name := filepath.Join(base, file.Name())
				f, err := platform.OpenNoFollow(root, name)
				if err != nil {
					continue
				}
				if info, e := f.Stat(); e == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= remaining {
					remaining -= info.Size()
					if prefetchCache(f, info.Size()) {
						queue = append(queue, pending{name, info.Size()})
					}
				}
				f.Close()
			}
			entries -= len(files)
			if entries == 0 || remaining == 0 {
				break
			}
		}
	}

	for _, file := range queue {
		select {
		case <-work.stop:
			return len(queue)
		default:
		}
		f, err := platform.OpenNoFollow(root, file.name)
		if err != nil {
			continue
		}
		if info, e := f.Stat(); e == nil && info.Mode().IsRegular() {
			_, _ = io.CopyN(io.Discard, f, file.size)
		}
		f.Close()
	}
	return len(queue)
}

func newAssetReadAhead() *assetReadAhead {
	return &assetReadAhead{stop: make(chan struct{}), done: make(chan struct{})}
}

func (work *assetReadAhead) close() {
	if work != nil {
		close(work.stop)
		<-work.done
	}
}

func (c *textureCache) warmTheme(style theme.Style) {
	if c.themeReadAhead != nil || c.catalog == nil || !silvestris.X2() || style.SameRegistry(theme.Style{}) {
		return
	}
	work := newAssetReadAhead()
	c.themeReadAhead = work
	open := c.catalog.OpenThemeResource
	go func() {
		defer close(work.done)
		namespace, paths := style.BitmapPaths()
		work.advise(namespace, paths, open)
	}()
}

func (c *textureCache) warmCursors(first string) {
	if c.cursorReadAhead != nil || c.catalog == nil || !silvestris.X2() {
		return
	}
	dir, file := path.Split(strings.ReplaceAll(first, "\\", "/"))
	ext := path.Ext(file)
	if dir == "" || ext == "" || strings.ContainsAny(dir+ext, "*?") {
		return
	}
	work := newAssetReadAhead()
	c.cursorReadAhead = work
	catalog := c.catalog
	go func() {
		defer close(work.done)
		names, err := catalog.Enumerate(dir + "*" + ext)
		if err != nil {
			return
		}
		work.advise("", cursorFiles(names, dir, file), func(_, name string) (io.ReadCloser, assets.Source, error) {
			return catalog.Open(name)
		})
	}()
}

func cursorFiles(names []string, dir, first string) []string {

	seen := map[string]bool{strings.ToLower(first): true}
	var files []string
	for _, name := range names {
		parent, file := path.Split(strings.ReplaceAll(name, "\\", "/"))
		key := strings.ToLower(file)
		if !strings.EqualFold(parent, dir) || seen[key] {
			continue
		}
		seen[key] = true
		files = append(files, name)
		if len(files) == readAheadFileBudget {
			break
		}
	}
	return files
}

func (c *textureCache) warmSpeaker(kfm string, manager *nap.KFMManager) {
	if c.catalog == nil || !silvestris.X2() {
		return
	}
	if c.speakerReadAhead != nil {
		select {
		case <-c.speakerReadAhead.done:
		default:
			return
		}
	}
	work := newAssetReadAhead()
	c.speakerReadAhead = work
	open := c.catalog.Open
	go func() {
		defer close(work.done)
		files := speakerClipFiles(kfm, manager.Sequences)
		work.advise("", files, func(_, path string) (io.ReadCloser, assets.Source, error) {
			return open(path)
		})
	}()
}

func speakerClipFiles(kfm string, sequences []nap.KFMSequence) []string {
	seen := make(map[string]bool)
	var paths []string
	for _, seq := range sequences {
		if seq.File == "" || seen[seq.File] {
			continue
		}
		seen[seq.File] = true
		paths = append(paths, nap.RelativeResource(kfm, seq.File))
		if len(paths) == readAheadFileBudget {
			break
		}
	}
	return paths
}

const readAheadFileBudget = 512

func (work *assetReadAhead) advise(namespace string, paths []string, open func(string, string) (io.ReadCloser, assets.Source, error)) {

	remaining := int64(8 << 20)
	for _, path := range paths[:min(len(paths), readAheadFileBudget)] {
		select {
		case <-work.stop:
			return
		default:
		}
		reader, src, err := open(namespace, path)
		if err != nil {
			continue
		}
		if src.Size > 0 && src.Size <= remaining {
			remaining -= src.Size
			if file, ok := reader.(*os.File); ok {
				prefetchCache(file, src.Size)
			}

			_, _ = io.CopyN(io.Discard, reader, src.Size)
		}
		reader.Close()
		if remaining == 0 {
			return
		}
	}
}
