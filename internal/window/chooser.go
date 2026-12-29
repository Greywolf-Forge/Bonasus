//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"

	"errors"
	"fmt"
	"runtime/cgo"
	"strings"
	"time"
	"unsafe"
)

type ChoiceRow struct {
	trailing                        int
	Label, Title, Detail            string
	Value, Icon, Portrait, Backdrop string `json:",omitempty"`
	IconSize                        int32  `json:",omitempty"`
	Disabled                        bool   `json:",omitempty"`
	InitialFocus                    bool   `json:",omitempty"`
	OpensModal                      bool   `json:",omitempty"`
}

type MenuLeaders struct {
	Title    string
	Rows     [][]ChoiceRow
	Selected string
}

type ChoicePage struct {
	Startup                        *StartupAction
	Badges                         *ChoiceBadges
	Picker                         WorldPicker
	PreviewMap, PlayerIcon         string
	PreviewSettings                [3]int32
	Credits                        *CreditsPage
	Information                    *MenuInformation
	FieldFocused                   func(group, row int)
	footerFocus                    func([]nodeRef)
	SummarySections                [][]string
	PlayerPortrait, PlayerBackdrop string
	PlayerHeading                  string
	FieldPrompts                   []string
	MainStart                      *MainStart
	MapSelector                    *MainStart

	MenuPanel    *MainStart
	split        *selectorSplit
	radioTable   *theme.RadioTableStyle
	primaryEvent string
	illustration *selectorIllustration

	MapDescription bool

	MenuFooter *MainStart

	MapDetailsOnly               bool
	Mapped                       func(MainStartBounds)
	Fields                       []MenuField
	ModalFields                  bool
	Summary                      []string
	Leaders                      *MenuLeaders
	World                        *WorldChoice
	Ready                        func()
	PointedRow                   func(int)
	Title, Back, Accept, Message string
	Rows                         []ChoiceRow
	Selected                     int
}

func (w *Window) Choose(page ChoicePage) (selected int, err error) {
	if e := w.check(); e != nil {
		return -1, e
	}
	if page.MapSelector != nil {

		styles, e := page.MapSelector.theme.RadioTable()
		if e != nil {
			return -1, e
		}
		page.radioTable = &styles
		if page.primaryEvent == "" {
			page.primaryEvent = nativeMapButtonName
		}
	}
	if page.MapDescription && page.MapSelector == nil {
		return -1, errors.New("map description requires a map selector")
	}
	var parent unsafe.Pointer
	var f C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &f) == 0 {
		return -1, errors.New(C.GoString(&f.text[0]))
	}
	scope := w.newNativeSceneScope()
	defer func() { err = errors.Join(err, scope.Close()) }()
	s := scene{w: w, nativeGuard: scope.guard, retainChild: scope.keepChild, chooser: scope}
	root := s.add(nodeRef(parent), "Control")
	if len(scope.ownedNodes) != 0 {
		scope.rootID = scope.ownedNodes[0]
	}
	if s.err != nil {
		return -1, s.err
	}
	var radio, leaderTable *menuRadioTable
	mountedCiv := -1
	bind := func(n nodeRef, signal string, hasText bool, use func(string)) {
		if !s.checkNativeGuard() {
			return
		}
		s.retainSignalEmitter(n)
		if s.err != nil {
			return
		}
		h := cgo.NewHandle(func(value string) {
			if scope.live() {
				use(value)
			}
		})
		scope.bindings = append(scope.bindings, h)
		s.listenText(n, signal, hasText, h)
	}
	listen := func(n nodeRef, signal string, use func()) { bind(n, signal, false, func(string) { use() }) }
	listen(root, "tree_exiting", func() {
		scope.retired = true
		s.err = errors.Join(s.err, scope.Close())
	})
	selected = 0
	if len(page.Rows) != 0 {
		selected = enabledChoice(page.Rows, page.Selected)
	}
	done := false

	var arrange, reportLayout func()
	if page.FieldPrompts != nil || page.World != nil {
		s.tree = &DialogTree{root: root, window: w}
		scope.menuScrolls = s.tree
		previous := w.menuScrollOwner
		w.menuScrollOwner = s.tree
		defer func(owner *DialogTree) { owner.retired = true; w.menuScrollOwner = previous }(s.tree)
	}
	if page.Startup != nil || page.Information != nil || page.ModalFields {
		s.tree = &DialogTree{window: w, root: root}
		finish := func(i int) { selected, done = i, true }
		if page.Startup != nil {
			var release func()
			arrange, release, err = s.startupAction(root, page, listen, finish)
			if release != nil {
				defer release()
			}
		} else if page.Information != nil {
			arrange, err = s.menuInformation(root, page, listen, finish)
		} else {
			arrange, err = s.modalFields(root, page, listen, func(n nodeRef, use func(string)) { bind(n, "text_changed", true, use) }, finish)
		}
		scope.bindings = append(scope.bindings, s.tree.textSignals...)
		if err != nil {
			return -1, err
		}
	} else if page.FieldPrompts != nil {
		arrange, err = s.finalSetupFields(root, page, listen, func(i int) { selected = i; done = true })
		if err != nil {
			return -1, err
		}
	} else if page.Fields != nil {
		arrange, err = s.menuFields(root, page, listen, func(n nodeRef, use func(string)) { bind(n, "text_changed", true, use) }, func(i int) { selected = i; done = true })
		if err != nil {
			return -1, err
		}
	} else if page.World != nil {
		arrange, err = s.worldChoice(root, page, listen, &scope.bindings, scope.live, func(accepted bool) {
			if !accepted {
				selected = -1
			}
			done = true
		})
		if err != nil {
			return -1, err
		}
		page.Ready = nil
	} else if page.Credits != nil {
		var actor canvasActor
		defer func() { err = errors.Join(err, actor.release(nil)) }()
		draw, e := s.credits(root, page, &actor)
		if e != nil {
			return -1, e
		}
		footer := page.MainStart.present(&s, root, page, &menuConfirmation{}, listen, func(int) { selected = -1; done = true })
		arrange = func() {
			footer()
			if s.err == nil && scope.live() && !done {
				draw()
			}
		}
	} else if page.MainStart != nil {
		arrange = page.MainStart.present(&s, root, page, nil, listen, func(i int) { selected = i; done = true })
	} else {

		picker := page.MapSelector
		if picker == nil {
			picker = page.MenuPanel
		}
		if picker == nil {
			return -1, errors.New("selector requires a mounted menu theme")
		}
		notice := page.Message != ""
		if notice && (len(page.Rows) != 0 || page.Accept != "" || page.MapSelector != nil) {
			return -1, errors.New("menu notice cannot own a selection")
		}
		if !notice && (page.Accept == "" || page.radioTable == nil || page.primaryEvent == "" || (page.MapSelector == nil && page.split == nil)) {
			return -1, errors.New("selector requires a GFC record table and confirmation")
		}
		var panel nodeRef
		var messageArea gfc.Rect
		{
			style, e := picker.theme.MapSelectorPanel()
			if e != nil {
				return -1, e
			}
			if style == nil {
				return -1, errors.New("menu selector requires Panel_Main_Style")
			}
			s.set(root, "set_anchors_and_offsets_preset", 15)
			var report SceneReport
			panel, e = s.panelControl(root, gfc.ScreenWidget{NamedStyle: *style, Rect: s.w.setupPanel(0, 0)}, &report, nil, false)
			if e != nil {
				return -1, e
			}
			if len(report.PendingGraphics) > 0 {
				return -1, fmt.Errorf("menu selector panel: %v", report.PendingGraphics)
			}
			s.set(panel, "set_mouse_filter", 2)
			dirty := true
			listen(root, "resized", func() { dirty = true })
			arrange = func() {
				if dirty {
					dirty = false
					size := s.observedRect(root)
					s.place(panel, s.w.setupPanel(int32(size[2]), int32(size[3])))
				}
			}
		}
		var title nodeRef
		var regions selectorBody
		if page.MapSelector != nil {
			var e error
			regions, e = page.MapSelector.selectorBody(&s, panel, page.Title, page.MapDetailsOnly, page.illustration)
			title = regions.title
			if e != nil {
				return -1, e
			}
		} else {
			st, e := page.MenuPanel.theme.PanelHeading()
			if e != nil {
				return -1, e
			}
			var area gfc.Rect
			title, area, e = s.pickerHeading(panel, strings.ToUpper(page.Title), st)
			if e == nil && notice {
				messageArea, e = s.selectorClient(area, st)
			} else if e == nil && page.split != nil {
				e = picker.splitSelector(&s, panel, area, st, *page.split, &regions)
			}
			if e != nil {
				return -1, e
			}
		}
		var shellBounds MainStartBounds
		shell := page
		if page.Mapped != nil {
			shell.Mapped = func(b MainStartBounds) { shellBounds = b }
		}
		footer := picker.present(&s, root, shell, &menuConfirmation{page.Accept, len(page.Rows) > 0 && selected >= 0}, listen, func(index int) {
			if index < 0 {
				selected = -1
			} else if page.Badges != nil && !page.Badges.Confirm(selected) {
				return
			}
			done = true
		})
		if s.err != nil {
			return -1, s.err
		}
		panelLayout := arrange
		arrange = func() { panelLayout(); footer() }
		if notice {
			style, font, e := picker.theme.MapDescription()
			if e != nil {
				return -1, e
			}
			doc, e := s.newStaticDocument(panel, style, font, messageArea, page.Message)
			if e != nil {
				return -1, e
			}
			defer func() { err = errors.Join(err, doc.Close()) }()
			listen(root, "resized", func() {
				if s.err == nil {
					s.err = doc.Resize(messageArea)
				}
			})
			if page.Mapped != nil {
				reportLayout = func() {
					actual := shellBounds
					actual.Panel = s.observedRect(panel)
					actual.Heading = s.text(title)
					actual.Description = s.documentBounds(doc)
					if s.err == nil {
						page.Mapped(actual)
					}
				}
			}
		} else {
			listParent, detailParent := regions.columns[0], regions.columns[1]
			listBounds := regions.listArea
			if page.split != nil {
				r := regions.rects[0]
				listBounds, err = menuBoxClient(page.split.styles[0], r.Width, r.Height, [4]int{0, -1, -1, -1})
				if err != nil {
					return -1, err
				}
			}
			var head, body nodeRef
			var leader *leaderMenuDetails
			var document *staticDocument
			if page.MapSelector != nil {
				head = regions.name
				s.place(head, regions.nameArea)
				if page.MapDescription {
					style, font, e := picker.theme.MapDescription()
					if e != nil {
						return -1, e
					}
					document, e = s.newStaticDocument(regions.details, style, font, regions.textArea, "")
					if e != nil {
						return -1, e
					}
					defer func() { err = errors.Join(err, document.Close()) }()
					listen(root, "resized", func() {
						if s.err == nil {
							s.err = document.Resize(regions.textArea)
						}
					})
				}
			} else {
				if page.Leaders != nil {
					leader, err = s.leaderMenuDetails(detailParent, regions.rects[1], page)
				} else {
					r := regions.rects[1]
					space, e := selectorBoxClient(page.split.styles[1], r.Width, r.Height)
					if e != nil {
						return -1, e
					}
					leader = &leaderMenuDetails{}
					err = s.recordLabels(detailParent, picker.theme, space, leader)
				}
				if err != nil {
					return -1, err
				}
				if leader.description != nil {
					defer func() { err = errors.Join(err, leader.description.Close()) }()
				}
				head, body = leader.name, leader.help
			}
			buttons := make([]nodeRef, len(page.Rows))
			if page.Leaders != nil && (page.radioTable == nil || len(page.Leaders.Rows) != len(page.Rows)) {
				return -1, errors.New("civilization selector requires its per-civilization leader records")
			}
			showLeader := func(_ int, row ChoiceRow) error {
				page.Leaders.Selected = row.Value
				if err := leader.preview.show(&s, row.Portrait, row.Icon, row.Backdrop); err != nil {
					return err
				}
				leaderName := row.Title
				if row.Value != "" && page.Rows[selected].Value != "" {
					leaderName += " - " + page.Rows[selected].Label
				}
				s.setFaceCaption(head, strings.ToUpper(leaderName), 4, leader.label)
				if s.err != nil {
					return s.err
				}
				help := strings.TrimSpace(row.Detail)
				if row.Value != "" {
					if detail := strings.TrimSpace(page.Rows[selected].Detail); detail != "" {
						if help != "" {
							help += "\n"
						}
						help += detail
					}
				}
				return leader.description.PresentCenteredCaption(help)
			}
			showRecord := func(i int, record ChoiceRow) {
				if len(page.Rows) == 0 {
					return
				}
				selected = i
				if page.Leaders != nil {
					rows := page.Leaders.Rows[i]
					if len(rows) == 0 {
						s.err = fmt.Errorf("SDK civilization %q has no selectable leaders", record.Value)
						return
					}
					index := 0
					for j, row := range rows {
						if row.Value == page.Leaders.Selected {
							index = j
							break
						}
					}
					s.err = showLeader(index, rows[index])
					return
				}
				if page.MapSelector != nil {
					if regions.preview.image != nil && page.Picker != nil {

						name, settings := page.PreviewMap, page.PreviewSettings
						if name == "" {
							name, settings = record.Value, [3]int32{-1, -1, -1}
							if name == "" {
								name = record.Label
							}
						}
						if s.err = regions.preview.world(&s, page.Picker, name, settings); s.err != nil {
							return
						}
					}

					area := regions.nameArea
					s.place(head, area)
					s.setFaceCaption(head, strings.ToUpper(record.Title), 1, regions.labelStyle)
					if regions.detailLabel != nil {
						s.setFaceCaption(regions.detailLabel, record.Detail, 1, regions.labelStyle)
					}
					width := int32(min(int(area.Width), max(0, s.integer(head, "get_content_width"))))
					area.X += area.Width/2 - width/2
					area.Width = width
					s.place(head, area)
				} else {
					s.setFaceCaption(head, record.Title, 1, leader.label)
					s.setFaceCaption(body, record.Detail, 1, leader.label)
				}
				if document != nil && s.err == nil {

					if s.err = document.SetText(record.Detail); s.err == nil {
						s.err = document.SetCaretPosition(0, 0)
					}
				}
			}
			if page.Badges != nil {
				if regions.detailLabel == nil {
					return -1, errors.New("row badges require a detail label")
				}
				for i := range page.Rows {
					page.Rows[i].trailing = badgeWidth
				}
			}
			var e error
			radio, e = s.menuRecordTable(scope, panel, listParent, listBounds, *page.radioTable, picker, page.primaryEvent, page.Rows, func(i int, record ChoiceRow) error {
				showRecord(i, record)
				if s.err == errNativeSceneScopeRetired {
					s.err = nil
				}
				return s.err
			}, nil)
			if e != nil {
				return -1, e
			}
			for i, id := range radio.ids {
				buttons[i] = s.objectByID(id)
			}

			var updateBadges func()
			if page.Badges != nil {
				updateBadges = s.mountChoiceBadges(radio, buttons, listen, page.Badges, func(i int, detail string) {
					page.Rows[i].Detail = detail
					if i == selected {
						s.setFaceCaption(regions.detailLabel, detail, 1, regions.labelStyle)
					}
				}, s.badgeActions(regions, listen, page.Badges, &selected, &done))
			}
			layout := arrange
			arrange = func() {
				if layout != nil {
					layout()
				}
				if s.err != nil {
					return
				}
				bounds := listBounds
				if regions.columns[0] != nil && page.split != nil {
					actual := s.observedRect(listParent)
					var e error
					bounds, e = menuBoxClient(page.split.styles[0], int32(actual[2]), int32(actual[3]), [4]int{0, -1, -1, -1})
					if e != nil {
						s.err = e
						return
					}
				}

				_, s.err = radio.advance(bounds)
				if s.err == nil && updateBadges != nil {
					updateBadges()
				}
				if s.err == nil && page.Leaders != nil {

					if selected < 0 {
						return
					}
					rows := page.Leaders.Rows[selected]
					icons := leader.table
					if mountedCiv != selected {
						if leaderTable != nil {
							if s.err = leaderTable.table.Close(); s.err != nil {
								return
							}
						}
						owner := selected
						leaderTable, s.err = s.menuRecordTable(scope, panel, detailParent, icons, leader.styles, picker, nativeLeaderButtonName, rows, func(i int, row ChoiceRow) error {
							if owner != selected {
								return nil
							}
							return showLeader(i, row)
						}, radio.messages)
						if s.err != nil {
							return
						}
						index := 0
						for j, row := range rows {
							if row.Value == page.Leaders.Selected {
								index = j
								break
							}
						}
						if s.err = leaderTable.initialize(index); s.err != nil {
							return
						}
						mountedCiv = selected
					}
					_, s.err = leaderTable.advance(icons)
				}
			}
			if page.Mapped != nil {
				reportLayout = func() {
					if s.err != nil {
						return
					}
					if !radio.ready || (page.Leaders != nil && (leaderTable == nil || !leaderTable.ready)) {
						return
					}

					actual := shellBounds
					actual.Panel = s.observedRect(panel)
					if radio != nil {
						var e error
						actual.RadioTable, e = radio.snapshot(&s)
						if e != nil {
							s.err = e
							return
						}
					}
					if leaderTable != nil {
						for _, id := range leaderTable.ids {
							actual.LeaderRows = append(actual.LeaderRows, s.observedRect(s.objectByID(id)))
						}
						actual.LeaderValue = page.Leaders.Selected
						actual.CivilizationValue = page.Rows[mountedCiv].Value
					}
					if document != nil {
						actual.Description = s.documentBounds(document)
					}
					if picker != nil {
						actual.Title = s.observedRect(title)
						actual.Heading = s.text(title)
						actual.TitleFontSize = s.integer(title, "get_theme_font_size", "normal_font_size")
					}
					if page.MapSelector != nil {
						if regions.details != nil {
							details := s.observedRect(regions.details)
							actual.Details = &details
						}
						actual.SelectedName = s.text(head)
						actual.NameBounds = s.observedRect(head)
						actual.NameFontSize = s.integer(head, "get_theme_font_size", "normal_font_size")

					}
					if radio != nil && page.MapSelector == nil {
						actual.SelectedName = s.text(head)
						if leader.description != nil {
							actual.Description = s.documentBounds(leader.description)
							actual.SelectedDetail = actual.Description.Text
						} else {
							actual.SelectedDetail = s.text(body)
						}
					}
					if regions.columns[0] != nil {
						for _, column := range regions.columns {
							actual.Columns = append(actual.Columns, s.observedRect(column))
						}
					}
					actual.Rows = make([][4]float32, len(buttons))
					for i, n := range buttons {
						actual.Rows[i] = s.observedRect(n)
					}
					page.Mapped(actual)
				}
			}
			s.err = errors.Join(s.err, radio.initialize(selected))
		}
	}
	if arrange != nil {
		arrange()
	}
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()
	for !done && scope.live() && s.err == nil {
		if scope.preview != nil {
			if e := scope.preview.advance(w, time.Now()); e != nil {
				return -1, e
			}
		}
		closed, e := w.Step()
		if e != nil {
			return -1, e
		}
		if closed {
			return -1, ErrClosed
		}
		if !scope.live() {
			break
		}
		if arrange != nil {
			arrange()
		}
		if !scope.live() {
			break
		}
		if reportLayout != nil {
			reportLayout()
		}
		if !scope.live() {
			break
		}
		if page.Ready != nil && (radio == nil || radio.ready) && (page.Leaders == nil || (leaderTable != nil && leaderTable.ready)) {
			page.Ready()
			page.Ready = nil
		}
		if !done && scope.live() && s.err == nil {
			<-tick.C
		}
	}
	if s.err == errNativeSceneScopeRetired {
		s.err = nil
	}
	if !scope.live() && !done {
		selected = -1
	}
	return selected, s.err
}

func (s *scene) documentBounds(document *staticDocument) *MenuDocumentBounds {
	edit := document.edit
	desc := &MenuDocumentBounds{RootID: document.rootID, Bounds: s.observedRect(document.root), Offset: edit.state.Offset, Client: edit.state.Client, Content: edit.state.Content, Text: s.text(edit.label), FontSize: s.integer(edit.label, "get_theme_font_size", "normal_font_size"), BBCode: s.integer(edit.label, "is_using_bbcode") != 0}
	if middle := edit.middle[1]; middle != nil {
		desc.Track = s.observedRect(middle.node)
	}
	return desc
}
