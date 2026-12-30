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
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/window"
)

type modLibrary struct {
	rules assets.ModRules
	gamecore.MenuOptions
	err      error
	versions []corepackage.Version
	failed   string
	chosen   bool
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
		if row.err == nil && checkCampaignHost != nil && (r.PrivateSettings || gamecore.IsolatedCampaign(r.DLL.SHA256) || len(row.Authors) > 0) {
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
	for _, option := range r.Contracts() {
		if option.Unavailable != nil {
			continue
		}
		images := make(map[string]corepackage.Version)
		if option.Bundled {
			images[option.Base.Image] = corepackage.Version{Build: option.Base}
		}
		for _, v := range option.Local {
			images[v.Image] = v
		}
		for _, v := range remote {
			if v.DLL == option.Base.DLL && v.ID == option.Base.ID {
				images[v.Image] = v
			}
		}
		start := len(r.versions)
		for _, v := range images {
			r.versions = append(r.versions, v)
		}
		slices.SortFunc(r.versions[start:], func(a, b corepackage.Version) int {
			switch {
			case a.Image == b.Image:
				return 0
			case a.Image == option.Base.Image:
				return 1
			case b.Image == option.Base.Image:
				return -1
			default:
				return b.Number() - a.Number()
			}
		})
	}
}

func (r modLibrary) candidate() string {
	if r.AuthorKey != "" {
		return ""
	}
	for _, v := range r.versions {
		if v.DLL == r.Base.DLL {
			return v.Image
		}
	}
	return ""
}

func (r modLibrary) contract(image string) gamecore.MenuOptions {
	for _, v := range r.versions {
		if v.Image != image {
			continue
		}
		for _, o := range r.Contracts() {
			if o.Base.DLL == v.DLL && o.Base.ID == v.ID {
				return o
			}
		}
	}
	return gamecore.MenuOptions{}
}

func (r modLibrary) upgrade() bool {
	next := r.candidate()
	return r.Current != "" && next != "" && next != r.Current
}

type modResponse struct {
	row     int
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
	case r.Base.ID == "" && len(r.Authors) == 0:
		return m.ready()
	case m.change != nil && r.Base == m.busy:
		return m.badge(window.BadgeBusy, "CORE_INSTALLING")
	}
	var b window.ChoiceBadge
	switch {
	case r.AuthorKey != "":
		b = m.badge(window.BadgeReady, "CORE_LOCAL")
		for _, a := range r.Authors {
			if r.AuthorKey == a.Key() {
				b.Detail += " · " + a.Label()
				break
			}
		}
	case r.Ready():
		b = m.badge(window.BadgeReady, "CORE_BUNDLED")
		for _, v := range r.versions {
			if v.Image == r.Current && v.Release != "" {
				b.Detail = "GameCore " + v.Release
			}
		}
		if r.CivSlots > 0 {
			b.Detail = m.withCapacity(r.CivSlots, b.Detail)
		}
		switch {
		case r.failed != "":
			b.Detail = m.ui.Text("CORE_CHANGE_FAILED")
			b.Actions[0] = m.ui.Text("CORE_RETRY")
		case r.upgrade():
			b.Actions[0] = m.ui.Text("CORE_UPDATE")
		case !hostenv.Offline() && m.index == nil && m.done == nil:
			b.Actions[0] = m.ui.Text("CORE_RETRY")
		}
	case r.failed != "":
		b = m.badge(window.BadgeRetry, "CORE_DOWNLOAD_FAILED")
	case len(r.Authors) != 0:
		b = m.badge(window.BadgeRetry, "CORE_LOCAL")
	case len(r.versions) > 0:
		b = m.badge(window.BadgeDownload, "CORE_DOWNLOAD")
		if len(r.Alternatives) != 0 {
			b.Detail = m.ui.Text("CORE_CHOOSE_VERSION")
		} else if r.Has(r.versions[0].Image) {
			b = m.badge(window.BadgeRetry, "CORE_VERIFIED")
		} else if r.Warning != nil {
			b.Detail = m.ui.Text("CORE_WRONG_FILE")
		}
	case m.done != nil:
		return m.badge(window.BadgeBusy, "CORE_CHECKING")
	case hostenv.Offline():
		return m.badge(window.BadgeUnavailable, "CORE_OFFLINE_MODE")
	case m.index == nil:
		return m.badge(window.BadgeRetry, "CORE_OFFLINE")
	default:
		return m.unavailable()
	}
	if len(r.versions) > 1 || len(r.Authors) != 0 {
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
			for _, o := range row.Contracts() {
				remote = append(remote, m.index.Versions(o.Base)...)
			}
		}
		row.choices(remote)
		m.badges[i] = m.status(i)
	}
}

func (m *modDownloads) lookup() {
	if hostenv.Offline() {
		return
	}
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
	case len(row.Authors) != 0 && (button == 1 || !row.Ready() || row.AuthorKey != ""):
		m.picking = true
		return true
	case button == 1 && len(row.versions) > 1:
		m.picking = true
		return true
	case row.failed != "":
		m.use(i, row.failed)
	case len(row.Alternatives) != 0 && len(row.versions) > 0 && !row.Ready():
		m.picking = true
		return true
	case len(row.versions) > 0 && (!row.Ready() || row.upgrade()):
		m.use(i, row.candidate())
	case m.done == nil:
		m.lookup()
		m.refresh()
	}
	return false
}

func (m *modDownloads) confirm(i int) bool {
	r := m.rows[i]
	if (len(r.Alternatives) != 0 && len(r.versions) > 0 || len(r.Authors) != 0) && !r.chosen && m.change == nil && r.err == nil {
		m.picking = true
		return true
	}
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
	target := r.contract(image)
	if m.change != nil || target.Base.ID == "" || !r.Has(image) && m.index == nil {
		return
	}
	if image == r.Current {
		m.rows[i].chosen = true
		return
	}
	m.busy = r.Base
	m.change = make(chan modResponse, 1)
	m.refresh()
	go func(ctx context.Context, index *corepackage.Index, done chan<- modResponse) {
		res := modResponse{row: i, build: r.Base, image: image}
		if !r.Has(image) {
			res.err = index.InstallVersion(ctx, os.Getenv("X5_GAMECORE_HOME"), target.Base, image)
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
				if i == res.row && (len(row.Alternatives) != 0 || len(row.Authors) != 0) {
					row.MenuOptions = res.options
					row.chosen = true
					continue
				}
				if row.AuthorKey != "" || len(row.Alternatives) != 0 {
					continue
				}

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

func (m *modDownloads) withCapacity(slots int, label string) string {
	return fmt.Sprintf("%d %s  ·  %s", slots, m.ui.Text("CORE_CIVS"), label)
}

func (m *modDownloads) versionPage(i int, l menuLabels) window.ChoicePage {
	r := m.rows[i]
	page := window.ChoicePage{Title: m.ui.Text("CORE_VERSION"), Back: l.Back, Accept: l.Next}
	add := func(key, name, status, source, image string) {
		page.Rows = append(page.Rows, window.ChoiceRow{
			Value: key, Title: r.rules.Name, Label: name + "  ·  " + status,
			Detail: status + " · " + source + " · " + image[:12] + "\n" + name,
		})
	}
	for j, v := range r.versions {
		name := v.Release
		if name == "" {
			name = m.ui.Text("CORE_BUNDLED_VERSION")
		}
		if slots := r.contract(v.Image).CivSlots; slots != 0 {
			name = m.withCapacity(slots, name)
		}
		info := m.ui.Text("CORE_DOWNLOAD_USE")
		switch {
		case r.Current == v.Image:
			page.Selected = j
			info = m.ui.Text("CORE_ACTIVE")
		case r.Has(v.Image):
			info = m.ui.Text("CORE_INSTALLED")
		}
		add(v.Image, name, info, "GameCore", v.Image)
	}
	for _, a := range r.Authors {
		info := m.ui.Text("CORE_LOCAL")
		if a.Key() == r.AuthorKey {
			page.Selected = len(page.Rows)
			info += " · " + m.ui.Text("CORE_ACTIVE")
		} else if a.Approved() {
			info += " · " + m.ui.Text("CORE_INSTALLED")
		}
		name := a.Label()
		if a.CivSlots() > 0 {
			name = m.withCapacity(a.CivSlots(), name)
		}
		add(a.Key(), name, info, a.Adapter(), a.Image())
	}
	return page
}
