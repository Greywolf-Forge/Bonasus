// SPDX-License-Identifier: MIT
package nap

func (b *currentPhysicalBoneLOD) clear() error {
	for {
		switch b.clearPhase {
		case 0:
			for b.clearGroup < int(b.state.nodes.size) {
				if b.clearGroup >= len(b.state.nodes.slots) {
					return unsupportedCurrent("BoneLOD Clear node extent exceeds its allocation")
				}
				if b.state.nodes.slots[b.clearGroup] != nil {
					b.freeCursor = 1
					b.freeCursor = 2
					b.nodeFrees++
				}
				b.clearGroup++
				b.freeCursor = 0
			}
			b.clearPhase, b.clearGroup = 1, 0
		case 1:
			for b.clearGroup < int(b.state.nodes.size) {
				b.state.nodes.slots[b.clearGroup] = nil
				b.clearGroup++
			}
			b.state.nodes.size = 0
			b.clearPhase, b.clearGroup = 2, 0
		case 2:
			for b.clearGroup < int(b.state.shapes.size) {
				if b.clearGroup >= len(b.state.shapes.slots) {
					return unsupportedCurrent("BoneLOD Clear shape extent exceeds its allocation")
				}
				group := b.state.shapes.slots[b.clearGroup]
				if group != nil {
					for b.clearPair < len(group) {
						pair := &group[b.clearPair]
						if !pair.null && !pair.freed {
							if b.freeCursor == 0 {
								if err := pair.skin.Release(); err != nil {
									return err
								}
								b.freeCursor = 1
							}

							pair.freed = true
							b.pairFrees++
						}
						b.clearPair++
						b.freeCursor = 0
					}
					b.freeCursor = 2
					b.freeCursor = 3
					b.innerFrees++
				}
				b.clearGroup++
				b.clearPair, b.freeCursor = 0, 0
			}
			b.clearPhase, b.clearGroup = 3, 0
		case 3:
			for b.clearGroup < int(b.state.shapes.size) {
				b.state.shapes.slots[b.clearGroup] = nil
				b.clearGroup++
			}
			b.state.shapes.size = 0
			b.clearPhase = 4
		case 4:
			b.tailCount = 0
			b.clearPhase = 5
		default:
			return nil
		}
	}
}

func (b *currentPhysicalBoneLOD) destroy() error {
	if err := b.clear(); err != nil {
		return err
	}

	b.arraysFreed |= 1
	b.arraysFreed |= 2
	b.arraysFreed |= 4
	return nil
}
