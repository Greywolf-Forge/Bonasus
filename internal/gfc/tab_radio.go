package gfc

func (d *Dialog) registerRadio(slot int, sectionChoice int32) {
	n := &d.Nodes[slot]
	root := d.rootOf(slot)
	n.RadioGroup = slot
	var ordinal int32
	for i, peer := range d.Nodes[:slot] {
		if peer.Kind != "RadioButton" || peer.Section != n.Section {
			continue
		}
		if n.Section {
			if d.rootOf(i) != root {
				continue
			}
		} else if d.Nodes[peer.Parent].Name != d.Nodes[n.Parent].Name {
			continue
		}
		n.RadioGroup = peer.RadioGroup
		ordinal++
	}
	n.RadioChoice = ordinal
	if n.Section {
		n.RadioChoice = sectionChoice
	}
	selection := d.Nodes[n.RadioGroup].RadioSelection
	if n.RadioGroup == slot || n.Value != 0 {
		selection = n.RadioChoice
	}
	d.selectRadio(slot, selection)
}

func (d *Dialog) rootOf(slot int) int {
	for d.Nodes[slot].Parent >= 0 {
		slot = d.Nodes[slot].Parent
	}
	return slot
}

func (d *Dialog) radioPeers(slot int) []int {
	var peers []int
	for i, n := range d.Nodes {
		if n.Kind == "RadioButton" && n.RadioGroup == d.Nodes[slot].RadioGroup {
			peers = append(peers, i)
		}
	}
	return peers
}

func (d *Dialog) selectRadio(slot int, choice int32) {
	d.Nodes[d.Nodes[slot].RadioGroup].RadioSelection = choice
	for _, i := range d.radioPeers(slot) {
		n := &d.Nodes[i]
		n.Value = 0
		if n.RadioChoice == choice {
			n.Value = 1
		}
	}
}
func (d *Dialog) setRadioChoice(slot int, choice int32) bool {
	if choice < 0 || int64(choice) >= int64(len(d.radioPeers(slot))) {
		return false
	}
	d.selectRadio(slot, choice)
	return true
}
func (o *Owner) resetRadioMember(id uint64, name string) error {
	d := o.readDialog(id)
	if d == nil {
		return nil
	}
	slot := d.namedSlot(name, false)
	if slot < 0 || d.Nodes[slot].Kind != "RadioButton" || d.Nodes[slot].RadioChoice == 0 {
		return nil
	}
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	n := &d.Nodes[slot]
	n.RadioChoice = 0
	d.selectRadio(slot, d.Nodes[n.RadioGroup].RadioSelection)
	o.paintRadio(id, d, slot, nil)
	return nil
}

func (o *Owner) paintRadio(id uint64, d *Dialog, slot int, source *ControlSource) {

	for _, i := range d.radioPeers(slot) {
		o.recordPaint(PaintTarget{Owner: id, Index: i}, source)
	}
}
