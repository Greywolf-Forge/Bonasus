// SPDX-License-Identifier: MIT
package nap

type currentEffectLinkList struct {
	head, tail *currentEffectLinkCell
	count      uint32
	retired    bool
}

type currentEffectLinkCell struct {
	next, previous *currentEffectLinkCell
	value          CurrentEffectReference
	list           *currentEffectLinkList
	retired        bool
}

var currentEmptyNodeEffects = &currentEffectLinkList{}

func currentNodeEffectsHeader(node *plotCurrentAV) (*currentEffectLinkList, error) {
	if node == nil || !node.effectLinksObserved {
		return nil, unsupportedCurrent("CURRENT Node has no reached physical effect-list header")
	}
	header := node.effectLinks
	if header == nil || header.retired {
		return nil, unsupportedCurrent("CURRENT Node effect-list header is NULL or retired")
	}
	return header, nil
}

func (cell *currentEffectLinkCell) borrow() (CurrentEffectReference, error) {
	if cell == nil || cell.retired || cell.list == nil || cell.list.retired {
		return CurrentEffectReference{}, unsupportedCurrent("CURRENT Node effect-list reached a retired cell allocation")
	}
	return cell.value, nil
}

func (list *currentEffectLinkList) length() int {
	if list == nil {
		return 0
	}
	return int(list.count)
}

func (list *currentEffectLinkList) references() []CurrentEffectReference {
	if list == nil {
		return nil
	}
	var refs []CurrentEffectReference
	for cell := list.head; cell != nil; cell = cell.next {
		refs = append(refs, cell.value)
	}
	return refs
}

func (list *currentEffectLinkList) find(ref CurrentEffectReference) *currentEffectLinkCell {
	for cell := list.head; cell != nil; cell = cell.next {
		if cell.value.node == ref.node {
			return cell
		}
	}
	return nil
}

func (list *currentEffectLinkList) prepend(ref CurrentEffectReference) *currentEffectLinkCell {
	cell := &currentEffectLinkCell{next: list.head, value: ref, list: list}
	if list.head == nil {
		list.tail = cell
	} else {
		list.head.previous = cell
	}
	list.count++
	list.head = cell
	return cell
}

func (list *currentEffectLinkList) append(ref CurrentEffectReference) *currentEffectLinkCell {
	cell := &currentEffectLinkCell{previous: list.tail, value: ref, list: list}
	if list.tail == nil {
		list.head = cell
	} else {
		list.tail.next = cell
	}
	list.count++
	list.tail = cell
	return cell
}

func (list *currentEffectLinkList) erase(cell *currentEffectLinkCell) CurrentEffectReference {
	if cell.previous == nil {
		list.head = cell.next
	} else {
		cell.previous.next = cell.next
	}
	if cell.next == nil {
		list.tail = cell.previous
	} else {
		cell.next.previous = cell.previous
	}
	value := cell.value

	cell.retired = true
	cell.value = CurrentEffectReference{}
	cell.next, cell.previous = nil, nil
	list.count--
	return value
}

func prependCurrentNodeEffect(node *plotCurrentAV, ref CurrentEffectReference) {
	if node.effectLinks == currentEmptyNodeEffects {
		node.effectLinks = &currentEffectLinkList{}
	}
	node.effectLinks.prepend(ref)
}

func copyCurrentEffectLinks(list *currentEffectLinkList, remap func(CurrentEffectReference) (CurrentEffectReference, error)) (*currentEffectLinkList, error) {
	if list == nil || list == currentEmptyNodeEffects {
		return list, nil
	}
	if list.retired {
		return nil, unsupportedCurrent("CURRENT snapshot reached a retired effect-list header")
	}
	copy := &currentEffectLinkList{}
	for cell := list.head; cell != nil; cell = cell.next {
		value, err := cell.borrow()
		if err != nil {
			return nil, err
		}
		if remap != nil {
			value, err = remap(value)
			if err != nil {
				return nil, err
			}
		}
		copy.append(value)
	}
	return copy, nil
}

func retireCurrentEffectLinkHeader(list *currentEffectLinkList) error {
	if list == nil || list.retired {
		return unsupportedCurrent("CURRENT Node effect-list terminal has no live allocation")
	}
	if list == currentEmptyNodeEffects {

		return unsupportedCurrent("CURRENT Node effect-list static sentinel terminal v00 is unqualified")
	}

	for cell := list.head; cell != nil; {
		if _, err := cell.borrow(); err != nil {
			return err
		}
		next := cell.next
		cell.retired = true
		cell.value = CurrentEffectReference{}
		cell.next, cell.previous = nil, nil
		cell = next
	}
	list.count = 0
	list.head = nil
	list.tail = nil
	list.retired = true
	return nil
}

func clearCurrentNodeEffectLinks(node *plotCurrentAV, visit func(CurrentEffectReference) error) error {
	header, err := currentNodeEffectsHeader(node)
	if err != nil {
		return err
	}
	if header == currentEmptyNodeEffects {
		return nil
	}
	for {
		cell := header.head
		value, err := cell.borrow()
		if err != nil {
			return err
		}
		header.erase(cell)
		if err := visit(value); err != nil {
			return err
		}
		header, err = currentNodeEffectsHeader(node)
		if err != nil {
			return err
		}
		if header.count != 0 {
			continue
		}
		if err := retireCurrentEffectLinkHeader(header); err != nil {
			return err
		}
		node.effectLinks = currentEmptyNodeEffects
		return nil
	}
}
