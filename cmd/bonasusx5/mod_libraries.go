//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"os"
	"slices"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/corepackage"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/window"
)

type modLibrary struct {
	rules assets.ModRules
	gamecore.MenuOptions
	err      error
	versions []corepackage.Version
	failed   string
}

func inspectModLibraries(ctx context.Context, loader playLoader, personal string, executable bool) ([]modLibrary, error) {
	rules, err := assets.ListModRules(ctx, loader.installation, personal)
	if err != nil {
		return nil, err
	}
	stock := loader.provider
	if path := os.Getenv("X5_MENU_STOCK"); os.Getenv("X5_CAMPAIGN_DIR") != "" && path != "" {
		stock = path
	}
	rows := make([]modLibrary, len(rules))
	for i, r := range rules {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row := &rows[i]
		row.rules = r
		if i != 0 && r.DLL.Base {
			row.err = rows[0].err
		} else {
			row.MenuOptions, row.err = gamecore.InspectMenu(r, stock, executable)
			if row.Warning != nil {
				fmt.Fprintf(os.Stderr, "GameCore %s: %v\n", r.Name, row.Warning)
			}
		}
		if row.err == nil && checkCampaignHost != nil && (r.PrivateSettings || gamecore.IsolatedCampaign(r.DLL.SHA256)) {
			row.err = checkCampaignHost()
		}
	}
	return rows, nil
}

func (r *modLibrary) choices(remote []corepackage.Version) {
	r.versions = nil
	if r.Base.ID == "" || r.err != nil {
		return
	}
	images := make(map[string]corepackage.Version)
	if r.Bundled {
		images[r.Base.Image] = corepackage.Version{Build: r.Base}
	}
	for _, v := range r.Local {
		images[v.Image] = v
	}
	for _, v := range remote {
		images[v.Image] = v
	}
	for _, v := range images {
		r.versions = append(r.versions, v)
	}
	slices.SortFunc(r.versions, func(a, b corepackage.Version) int {
		if a.Image == b.Image {
			return 0
		}
		if a.Image == r.Base.Image {
			return 1
		}
		if b.Image == r.Base.Image {
			return -1
		}
		return b.Number() - a.Number()
	})
}

func (r modLibrary) upgrade() bool {
	return r.Current != "" && len(r.versions) > 1 && r.versions[0].Image != r.Current
}

type modResponse struct {
	index   *corepackage.Index
	build   corepackage.Build
	image   string
	options gamecore.MenuOptions
	err     error
}

type modDownloads struct {
	ctx          context.Context
	rows         []modLibrary
	badges       []window.ChoiceBadge
	ui           gametext.InterfaceText
	index        *corepackage.Index
	done, change chan modResponse
	busy         corepackage.Build
	picking      bool
}

func (m *modDownloads) badge(kind window.BadgeKind, message string) window.ChoiceBadge {
	return window.ChoiceBadge{Kind: kind, Detail: m.ui.Text(message)}
}

func (m *modDownloads) open() *window.ChoiceBadges {
	m.badges = make([]window.ChoiceBadge, len(m.rows))
	if slices.ContainsFunc(m.rows, func(r modLibrary) bool { return r.err == nil && r.Base.ID != "" }) {
		m.lookup()
	}
	m.refresh()
	return &window.ChoiceBadges{Read: m.read, Confirm: m.confirm, Action: m.action}
}

func (m *modDownloads) ready() window.ChoiceBadge {
	return m.badge(window.BadgeReady, "CORE_READY")
}

func (m *modDownloads) unavailable() window.ChoiceBadge {
	return m.badge(window.BadgeUnavailable, "CORE_UNAVAILABLE")
}

func (m *modDownloads) status(i int) window.ChoiceBadge {
	r := m.rows[i]
	switch {
	case r.err != nil:
		return m.unavailable()
	case r.rules.DLL.Base && i != 0:
		return m.badge(window.BadgeReady, "CORE_BTS")
	case r.Base.ID == "":
		return m.ready()
	case r.Base == m.busy:
		return m.badge(window.BadgeBusy, "CORE_INSTALLING")
	}
	var b window.ChoiceBadge
	switch {
	case r.Ready():
		b = m.badge(window.BadgeReady, "CORE_BUNDLED")
		for _, v := range r.versions {
			if v.Image == r.Current && v.Release != "" {
				b.Detail = "GameCore " + v.Release
			}
		}
		switch {
		case r.failed != "":
			b.Detail = m.ui.Text("CORE_CHANGE_FAILED")
			b.Actions[0] = m.ui.Text("CORE_RETRY")
		case r.upgrade():
			b.Actions[0] = m.ui.Text("CORE_UPDATE")
		case m.index == nil && m.done == nil:
			b.Actions[0] = m.ui.Text("CORE_RETRY")
		}
	case r.failed != "":
		b = m.badge(window.BadgeRetry, "CORE_DOWNLOAD_FAILED")
	case len(r.versions) > 0:
		b = m.badge(window.BadgeDownload, "CORE_DOWNLOAD")
		if r.Has(r.versions[0].Image) {
			b = m.badge(window.BadgeRetry, "CORE_VERIFIED")
		} else if r.Warning != nil {
			b.Detail = m.ui.Text("CORE_WRONG_FILE")
		}
	case m.done != nil:
		return m.badge(window.BadgeBusy, "CORE_CHECKING")
	case m.index == nil:
		return m.badge(window.BadgeRetry, "CORE_OFFLINE")
	default:
		return m.unavailable()
	}
	if len(r.versions) > 1 {
		b.Actions[1] = m.ui.Text("CORE_CHOOSE_VERSION")
	}
	if m.change != nil {
		b.Actions = [2]string{}
	}
	return b
}

func (m *modDownloads) refresh() {
	for i := range m.rows {
		row := &m.rows[i]
		var remote []corepackage.Version
		if m.index != nil && row.Base.ID != "" {
			remote = m.index.Versions(row.Base)
		}
		row.choices(remote)
		m.badges[i] = m.status(i)
	}
}

func (m *modDownloads) lookup() {
	m.done = make(chan modResponse, 1)
	go func(ctx context.Context, done chan<- modResponse) {
		idx, err := corepackage.Fetch(ctx)
		done <- modResponse{index: idx, err: err}
	}(m.ctx, m.done)
}

func (m *modDownloads) action(i, button int) bool {
	if m.change != nil {
		return false
	}
	row := m.rows[i]
	switch {
	case button == 1 && len(row.versions) > 1:
		m.picking = true
		return true
	case row.failed != "":
		m.use(i, row.failed)
	case len(row.versions) > 0 && (!row.Ready() || row.upgrade()):
		m.use(i, row.versions[0].Image)
	case m.done == nil:
		m.lookup()
		m.refresh()
	}
	return false
}

func (m *modDownloads) confirm(i int) bool {
	switch m.badges[i].Kind {
	case window.BadgeReady, window.BadgeUnavailable:

		return true
	case window.BadgeBusy:
		return false
	}
	return m.action(i, 0)
}

func (m *modDownloads) use(i int, image string) {
	r := m.rows[i]
	if m.change != nil || image == r.Current || !r.Has(image) && m.index == nil {
		return
	}
	m.busy = r.Base
	m.change = make(chan modResponse, 1)
	m.refresh()
	go func(ctx context.Context, index *corepackage.Index, done chan<- modResponse) {
		res := modResponse{build: r.Base, image: image}
		if !r.Has(image) {
			res.err = index.InstallVersion(ctx, os.Getenv("X5_GAMECORE_HOME"), r.Base, image)
		}
		if res.err == nil {
			res.err = ctx.Err()
		}
		if res.err == nil {
			res.options, res.err = gamecore.ActivateMenu(r.rules, image)
		}
		done <- res
	}(m.ctx, m.index, m.change)
}

func (m *modDownloads) read() []window.ChoiceBadge {
	select {
	case res := <-m.done:
		m.done, m.index = nil, res.index
		if res.err != nil {
			fmt.Fprintln(os.Stderr, "GameCore index:", res.err)
		}
		m.refresh()
	default:
	}
	select {
	case res := <-m.change:
		m.change, m.busy = nil, corepackage.Build{}
		if res.err != nil {
			fmt.Fprintln(os.Stderr, "GameCore selection:", res.err)
		}
		for i := range m.rows {
			row := &m.rows[i]
			if row.err != nil || row.Base != res.build {
				continue
			}
			row.failed = res.image
			if res.err == nil {
				row.failed = ""

				row.Local = res.options.Local
				row.Current = res.options.Current
				if !row.Has(row.Current) {
					row.Current = ""
				}
			}
		}
		m.refresh()
	default:
	}
	return m.badges
}

func (m *modDownloads) versionPage(i int, l menuLabels) window.ChoicePage {
	r := m.rows[i]
	page := window.ChoicePage{Title: m.ui.Text("CORE_VERSION"), Back: l.Back, Accept: l.Next}
	for j, v := range r.versions {
		name := v.Release
		if name == "" {
			name = m.ui.Text("CORE_BUNDLED_VERSION")
		}
		info := m.ui.Text("CORE_DOWNLOAD_USE")
		switch {
		case r.Current == v.Image:
			page.Selected = j
			info = m.ui.Text("CORE_ACTIVE")
		case r.Has(v.Image):
			info = m.ui.Text("CORE_INSTALLED")
		}
		page.Rows = append(page.Rows, window.ChoiceRow{Value: v.Image, Label: name + "  ·  " + info, Title: r.rules.Name, Detail: "GameCore " + name + "  ·  " + v.Image[:12]})
	}
	return page
}
