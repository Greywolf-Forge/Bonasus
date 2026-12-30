//go:build libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/window"
	"image/png"
)

func init() { runtime.LockOSThread() }

func playRendererBackend(name string) (window.RendererBackend, error) {
	switch name {
	case "opengl":
		return window.RendererCompatibility, nil
	case "vulkan":
		return window.RendererForwardPlus, nil
	default:
		return 0, fmt.Errorf("invalid --renderer %q: expected opengl or vulkan", name)
	}
}

func runWindow(args []string, out io.Writer) error {
	f := flag.NewFlagSet("window-probe", flag.ContinueOnError)
	f.SetOutput(out)
	lib := f.String("libgodot", os.Getenv("X5_LIBGODOT"), "qualified LibGodot shared library")
	root := f.String("project", "", "Godot project directory (default creates a private scene)")
	backendName := f.String("renderer", "opengl", "presentation backend: opengl or vulkan")
	width := f.Int("width", 640, "initial client width")
	height := f.Int("height", 480, "initial client height")
	if e := f.Parse(args); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected extra window arguments")
	}

	backend, err := playRendererBackend(*backendName)
	if err != nil {
		return err
	}

	var data window.Display
	var colors []string
	var renderer string
	var frames int
	e := withPresentationScene(window.Config{Library: *lib, Project: *root, Backend: backend, Width: *width, Height: *height}, func(w *window.Window) error {
		var e error
		for _, rgb := range []uint32{0xff0000, 0x00ff00} {
			if e = w.Clear(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb)); e != nil {
				return e
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				stop, e := w.Step()
				if e != nil {
					return e
				}
				if stop {
					return errors.New("window closed before pixel observation")
				}
				frames++
				got, e := w.Pixel()
				if e == nil && got == rgb {
					colors = append(colors, fmt.Sprintf("#%06x", got))
					break
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("expected window pixel #%06x, saw #%06x: %v", rgb, got, e)
				}
			}
		}
		renderer, e = w.Adapter()
		if e != nil {
			return e
		}
		data, e = w.Display()
		return e
	})
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(struct {
		Display window.Display
		Pixels  []string
		Adapter string
		Frames  int
		Closed  bool
	}{data, colors, renderer, frames, true})
}

func presentationProject(cfg window.Config) (string, error) {
	var method string
	switch cfg.Backend {
	case window.RendererCompatibility:
		method = "gl_compatibility"
	case window.RendererForwardPlus:
		method = "forward_plus"
	default:
		return "", errors.New("invalid presentation renderer backend")
	}
	if (cfg.ViewportWidth != 0) != (cfg.ViewportHeight != 0) || cfg.ViewportWidth < 0 || cfg.ViewportHeight < 0 {
		return "", errors.New("invalid presentation viewport size")
	}
	userDir := "godot/app_userdata/BonasusX5"
	if runtime.GOOS == "windows" {
		userDir = "Godot/app_userdata/BonasusX5"
	}
	project := fmt.Sprintf("config_version=5\n[application]\nconfig/name=\"Bonasus\"\nconfig/use_custom_user_dir=true\nconfig/custom_user_dir_name=%q\nboot_splash/show_image=false\nboot_splash/bg_color=Color(0, 0, 0, 1)\nrun/main_scene=\"res://main.tscn\"\n[rendering]\nrenderer/rendering_method=%q\n", userDir, method)
	project += "textures/streaming/enabled=false\n[display]\n"
	if cfg.ViewportWidth > 0 {
		project += fmt.Sprintf("window/size/viewport_width=%d\nwindow/size/viewport_height=%d\n", cfg.ViewportWidth, cfg.ViewportHeight)
	}
	if cfg.Resizable {
		project += "window/size/resizable=true\nwindow/size/maximize_disabled=false\n"
	} else {
		project += "window/size/resizable=false\nwindow/size/maximize_disabled=true\n"
	}
	if cfg.ViewportWidth > 0 {
		project += "window/stretch/mode=\"viewport\"\nwindow/stretch/aspect=\"keep\"\nwindow/stretch/scale=1.0\nwindow/stretch/scale_mode=\"fractional\"\n"
	}
	if cfg.DisableVSync {
		project += "window/vsync/vsync_mode=0\n"
	}
	return project, nil
}

func withPresentationScene(cfg window.Config, use func(*window.Window) error) error {
	if cfg.Project == "" {
		project, e := presentationProject(cfg)
		if e != nil {
			return e
		}
		dir, e := os.MkdirTemp("", "bonasusx5-window-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(dir)
		if e = os.Mkdir(filepath.Join(dir, ".godot"), 0700); e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, ".godot", "global_script_class_cache.cfg"), []byte("list=[]\n"), 0600); e != nil {
			return e
		}
		cfg.Project = dir

		cfg.Title = "Bonasus"
		scene := "[gd_scene format=3]\n[node name=\"Bonasus\" type=\"Node\"]\n"
		if e = os.WriteFile(filepath.Join(dir, "project.godot"), []byte(project), 0600); e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, "main.tscn"), []byte(scene), 0600); e != nil {
			return e
		}
	}
	return window.WithWindow(cfg, use)
}

func runOnDisplay(enabled bool, catalog *assets.Catalog, capturePNG string, hold time.Duration, readFrame func() *gfc.Frame, interaction *gfc.Interaction, run func(*window.Display) error) (report *window.SceneReport, err error) {
	if !enabled {
		return nil, run(nil)
	}
	cfg := window.Config{Library: os.Getenv("X5_LIBGODOT"), Width: 1024, Height: 768}
	err = withPresentationScene(cfg, func(w *window.Window) (err error) {
		if e := w.SetImageSource(catalog); e != nil {
			return e
		}
		if _, err = w.Step(); err != nil {
			return err
		}
		capture, err := w.Display()
		if err != nil {
			return err
		}
		var prepared <-chan struct{}
		if interaction != nil {
			if err := w.Listen(interaction.Inbox); err != nil {
				return err
			}
			prepared = interaction.Ready()
			defer interaction.Stop()
		}
		var timer *time.Timer
		var elapsed <-chan time.Time
		done := make(chan error, 1)
		go func() { done <- run(&capture) }()
		var tree *window.DialogTree
		defer func() { err = errors.Join(err, tree.Close()) }()
		tick := time.NewTicker(time.Second / 60)
		defer tick.Stop()
		step := func() error {
			frame := readFrame()
			tree, err = w.Draw(frame, tree)
			if err != nil {
				return err
			}
			closed, e := w.Step()
			if e != nil {
				return e
			}
			if closed {
				return errors.New("presentation window was closed")
			}
			return nil
		}
		for {
			select {
			case e := <-done:
				if e != nil {
					return e
				}
				for i := 0; i < 2; i++ {
					if e = step(); e != nil {
						return e
					}
				}
				if tree != nil {
					v, e := tree.Observe()
					if e != nil {
						return e
					}
					report = &v
				}
				if capturePNG != "" {
					image, e := w.Capture()
					if e != nil {
						return e
					}
					file, e := os.Create(capturePNG)
					if e != nil {
						return e
					}
					return errors.Join(png.Encode(file, image), file.Close())
				}
				return nil
			case <-prepared:
				prepared = nil
				for i := 0; i < 2; i++ {
					if err := step(); err != nil {
						interaction.Stop()
						return errors.Join(err, <-done)
					}
				}
				fmt.Fprintln(os.Stderr, "GFC input window ready")
				timer = time.NewTimer(hold)
				defer timer.Stop()
				elapsed = timer.C
			case <-elapsed:
				elapsed = nil
				interaction.Stop()
			case <-tick.C:
				if e := step(); e != nil {
					if interaction != nil {
						interaction.Stop()
					}
					return errors.Join(e, <-done)
				}
			}
		}
	})
	return report, err
}
