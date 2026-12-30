//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/playerupdate"
	"bonasusx5/internal/portable/layout"
	"bonasusx5/internal/window"
)

type updateDialog struct {
	choose func(window.ChoicePage) (int, error)
	page   window.ChoicePage
	cancel string
	ui     gametext.InterfaceText
}

func (d updateDialog) show(rows [][2]string, accept, cancel string, completed <-chan struct{}, progress func() int) (bool, error) {
	p := d.page
	if progress != nil {
		rows = append(rows, [2]string{d.ui.Text("UPDATE_PROGRESS"), "100%"})
	}
	p.Information = &window.MenuInformation{Logo: "Resource/Temp/civ4_title.tga", Rows: rows, Cancel: cancel, Completed: completed, Progress: progress}
	p.Accept = accept
	n, err := d.choose(p)
	return n == 0 && err == nil, err
}

func (d updateDialog) message(label, value string) (bool, error) {
	_, err := d.show([][2]string{{"GitHub", "Greywolf-Forge/Bonasus"}, {label, value}}, "OK", "", nil, nil)
	return false, err
}

func (d updateDialog) failure(err error) (bool, error) {
	fmt.Fprintln(os.Stderr, "Bonasus update:", err)
	label := d.ui.Text("UPDATE_FAILED")
	switch {
	case errors.Is(err, playerupdate.ErrAssets), errors.Is(err, playerupdate.ErrIntegrity):
		return d.message(label, d.ui.Text("UPDATE_INTEGRITY"))
	case errors.Is(err, os.ErrPermission), errors.Is(err, os.ErrExist), errors.Is(err, os.ErrNotExist):
		return d.message(label, d.ui.Text("UPDATE_WRITE"))
	}
	return d.message(label, d.ui.Text("UPDATE_RETRY"))
}

func (d updateDialog) wait(status string, progress func() int, task func(context.Context) error) (bool, error) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var taskErr error
	go func() {
		defer close(done)
		taskErr = task(ctx)
	}()
	ok, err := d.show([][2]string{{"GitHub", "Greywolf-Forge/Bonasus"}, {"Bonasus", status}}, d.cancel, "", done, progress)
	cancel()
	<-done
	if !ok {
		return false, err
	}
	if taskErr != nil {
		return d.failure(taskErr)
	}
	return true, nil
}

func checkUpdates(w *window.Window, page window.ChoicePage, title string, labels menuLabels) (bool, error) {
	page.Ready, page.PointedRow, page.Mapped = nil, nil, nil
	page.Title = title
	d := updateDialog{w.Choose, page, labels.Cancel, labels.ui}
	if hostenv.Offline() {
		return d.message("Bonasus", d.ui.Text("CORE_OFFLINE_MODE"))
	}
	exe, err := os.Executable()
	if err != nil {
		return d.failure(err)
	}
	dir := filepath.Dir(exe)
	bound, err := layout.Open(dir)
	if err != nil {
		return d.failure(err)
	}
	version := strings.TrimPrefix(os.Getenv(hostenv.PackageVersion), "v")
	if bound == nil || !playerupdate.CanRequest(dir, version) {
		version = ""
	}
	return d.run(dir, version)
}

func (d updateDialog) run(dir, current string) (bool, error) {
	var next *playerupdate.Release
	base := current
	if base == "" {
		base = "0.0.0-alpha"
	}
	ok, err := d.wait(d.ui.Text("UPDATE_CHECK"), nil, func(ctx context.Context) error {
		var e error
		next, e = playerupdate.Latest(ctx, base)
		return e
	})
	if !ok {
		return false, err
	}
	if current == "" {
		if next == nil {
			return d.message("Bonasus", d.ui.Text("UPDATE_EMPTY"))
		}
		return d.message(d.ui.Text("UPDATE_LATEST"), next.Version)
	}
	if next == nil {
		return d.message("Bonasus "+current, d.ui.Text("UPDATE_CURRENT"))
	}
	size := fmt.Sprintf("%s (%.1f MiB)", next.Version, float64(next.Size)/(1<<20))
	ok, err = d.show([][2]string{
		{"GitHub", "Greywolf-Forge/Bonasus"},
		{d.ui.Text("CORE_INSTALLED"), current},
		{d.ui.Text("UPDATE_AVAILABLE"), size},
		{d.ui.Text("UPDATE_EXIT"), d.ui.Text("UPDATE_BACKUP")},
	}, d.ui.Text("UPDATE_ACCEPT"), d.cancel, nil, nil)
	if !ok {
		return false, err
	}
	var progress playerupdate.Progress
	ok, err = d.wait(d.ui.Text("UPDATE_FETCH")+" "+size, func() int { return progress.Percent(*next) }, func(ctx context.Context) error {
		return next.Download(ctx, dir, &progress)
	})
	if !ok {
		return false, err
	}
	if err = next.Request(dir); err != nil {
		return d.failure(err)
	}
	return true, nil
}
