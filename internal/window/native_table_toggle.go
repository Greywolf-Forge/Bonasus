//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"image"
	"runtime/cgo"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type nativeToggleContent struct {
	trailing int
	Style    theme.Style
	Text     string
	Icon     string
	IconSize int32
}

func (c nativeToggleContent) query(s *scene) (image.Point, error) {
	if c.Icon != "" {
		g, err := c.Style.AttachedButton()
		if err != nil {
			return image.Point{}, err
		}
		return g.Preferred(c.iconExtent())
	}
	q, err := s.queryToggle(c.Style, c.Text)
	return q.preferred, errors.Join(err, s.err)
}

func (c nativeToggleContent) iconExtent() image.Point {
	return image.Pt(int(c.IconSize), int(c.IconSize))
}

type nativeToggleBinding struct {
	table             *nativeTable
	pos               gfc.TablePosition
	controlID, slotID uint64
	content           nativeToggleContent
	skin              *tabToggleSkin
	art               *buttonVisual
	choice            *gfc.ChoiceMember
	children          [][2]uint64
}

func (b *nativeToggleBinding) check() error {
	d := b.table
	if _, err := d.current(); err != nil {
		return err
	}
	view := d.view
	slot, ok := view.slots[b.pos]
	if !ok || slot.id != b.slotID || view.children[b.pos] != b.controlID {
		return errors.New("native Toggle cell binding changed")
	}
	s := scene{w: d.window}
	cell := [...][2]uint64{{b.slotID, view.contentID}, {b.controlID, b.slotID}}
	if err := s.checkEdges(cell[:]); err != nil {
		return err
	}
	return s.checkEdges(b.children)
}
func (b *nativeToggleBinding) retain(id, parentID uint64) {
	if b.table.released {
		return
	}
	b.table.keepNode(id)
	for i := range b.children {
		if b.children[i][0] == id {
			b.children[i][1] = parentID
			return
		}
	}
	b.children = append(b.children, [2]uint64{id, parentID})
}
func (b *nativeToggleBinding) scene() scene {
	return scene{w: b.table.window, nativeGuard: b.check, retainChild: b.retain}
}
func (b *nativeToggleBinding) owner() toggleVisualOwner {
	d := b.table
	return toggleVisualOwner{
		current: func() bool {
			if d.retired || d.released {
				return false
			}
			if err := b.check(); err != nil {
				d.fail(err)
				return false
			}
			return true
		},
		scene:      b.scene,
		fail:       func(s *scene, err error) { d.fail(errors.Join(err, s.err)) },
		keepSignal: func(h cgo.Handle) { d.bindings = append(d.bindings, h) },
	}
}
func (b *nativeToggleBinding) refresh(_ *scene) error {
	s := b.scene()
	if !s.checkNativeGuard() {
		return s.err
	}
	node := s.objectByID(b.controlID)
	active, err := s.buttonWindowActive(node)
	if err != nil {
		return err
	}
	return b.update(&s, node, active)
}

func (b *nativeToggleBinding) update(s *scene, node nodeRef, active bool) error {
	if b.art != nil {
		b.art.refresh(s, active)
		return s.err
	}
	return b.skin.update(s, node, active)
}

func (d *nativeTable) BindToggle(pos gfc.TablePosition, content nativeToggleContent) (err error) {
	if _, err = d.current(); err != nil {
		return err
	}
	if d.toggleBindings[pos] != nil {
		return errors.New("native Table Toggle is already bound")
	}
	view := d.view
	slot, ok := view.slots[pos]
	if !ok {
		return errors.New("native Table has no requested Toggle slot")
	}
	id := view.widget.Table.Cells[pos].Control
	read := scene{w: d.window}
	node := read.objectByID(id)
	if content.Icon != "" {
		if node == nil || read.integer(node, "is_class", "Button") == 0 || read.integer(node, "is_toggle_mode") == 0 {
			return errors.Join(read.err, errors.New("native bitmap choice requires an actual toggle Button"))
		}
		if content.IconSize <= 0 || content.Text != "" {
			return errors.New("native bitmap choice requires a single sized image")
		}
	} else if node == nil || read.integer(node, "is_class", "CheckBox") == 0 {
		return errors.Join(read.err, errors.New("native Toggle requires an actual CheckBox receiver"))
	}
	if content.Style.Name == "" {
		return errors.New("native Toggle requires an authored style")
	}

	b := &nativeToggleBinding{table: d, pos: pos, controlID: id, slotID: slot.id, content: content}
	if d.toggleBindings == nil {
		d.toggleBindings = make(map[gfc.TablePosition]*nativeToggleBinding)
	}
	d.toggleBindings[pos] = b
	defer func() {
		if err != nil && d.toggleBindings[pos] == b {
			delete(d.toggleBindings, pos)
		}
	}()
	var caption *tabToggleCaption
	var geometry theme.ButtonAttachment
	if content.Icon != "" {
		geometry, err = attachedButtonGeometry(content.Style)
	} else {
		if err = validateToggleImages(content.Style); err != nil {
			return err
		}
		assigned := image.Pt(int(slot.rect.Width), int(slot.rect.Height))
		caption, _, err = read.prepareToggleCaption(content.Style, content.Text, &assigned)
	}
	if err != nil {
		return err
	}

	if err = d.Bind(pos); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			d.fail(err)
			err = errors.Join(d.err, d.Close())
		}
	}()
	s := b.scene()
	if !s.checkNativeGuard() {
		return s.err
	}
	if content.Icon != "" {
		err = b.bindArt(&s, node, geometry)
	} else {
		err = b.bindText(&s, node, caption)
	}
	if err != nil {
		return err
	}

	current := view.slots[pos].rect
	if err = view.set(&s, id, slot.id, "set_position", vec2{float32(current.X), float32(current.Y)}); err != nil {
		return err
	}
	current = view.slots[pos].rect
	if err = view.set(&s, id, slot.id, "set_size", vec2{float32(current.Width), float32(current.Height)}); err != nil {
		return err
	}
	if err = b.refresh(&s); err != nil {
		return err
	}
	d.refreshers = append(d.refreshers, b.refresh)
	return s.err
}

func (b *nativeToggleBinding) bindText(s *scene, node nodeRef, caption *tabToggleCaption) error {
	if err := s.tabToggleMetrics(node, b.content.Style); err != nil {
		return err
	}
	var err error
	b.skin, err = s.bindOwnedToggleSkin(node, b.content.Style, false, node, b.owner())
	if err != nil {
		return err
	}

	current := b.table.view.slots[b.pos].rect
	assigned := image.Pt(int(current.Width), int(current.Height))
	caption.trailing = b.content.trailing
	available, err := caption.geometry.Content.AvailableText(assigned, caption.bitmap)
	if err != nil {
		return err
	}
	caption.prepared, _, err = caption.crop.project(s, caption.natural, max(0, available.X-caption.trailing))
	if err != nil {
		return err
	}
	if err = b.skin.mountPreparedCaption(s, caption, assigned, false, b.owner()); err != nil {
		return err
	}
	if len(b.children) != 3 {
		return fmt.Errorf("native Toggle expected actual clip/text/shadow, got %d", len(b.children))
	}
	return s.err
}

func (b *nativeToggleBinding) bindArt(s *scene, node nodeRef, geometry theme.ButtonAttachment) error {
	style := b.content.Style
	skin := s.w.buttonSkin(style, false)
	if skin.err != nil {
		return skin.err
	}
	if err := s.buttonContentBox(node, [4]int32{}); err != nil {
		return err
	}
	s.set(node, "set_flat", true)
	rect := b.table.view.slots[b.pos].rect
	rect.X, rect.Y = 0, 0
	paint := &resizeSkin{state: make(map[string]*resizeThemePaint, len(skin.slot))}
	materials := make([]*resizeThemePaint, len(skin.materials))
	for i, layers := range skin.materials {
		p, err := s.newResizeThemePaint(node, layers, rect, 0)
		if err != nil {
			return err
		}
		materials[i] = p
	}
	for key, i := range skin.slot {
		paint.state[key] = materials[i]
	}
	content := &attachedButtonContent{geometry: geometry, style: style, control: node, natural: b.content.iconExtent()}
	content.mountClip(s)
	if _, err := content.mountArt(s, b.content.Icon); err != nil {
		return err
	}
	b.art = &buttonVisual{control: node, content: content, retained: paint, toggles: true}
	return s.err
}
