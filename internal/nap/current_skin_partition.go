// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentSkinPartitionView struct{ partition *currentSkinPartition }

func (v CurrentSkinPartitionView) Admit() error {
	if v.partition == nil {
		return unsupportedCurrent("Skin partition renderer borrow has no physical owner")
	}
	return currentSkinRendererBorrow(v.partition.current).Admit()
}

func (s *CurrentTree) SkinPartition(handle *CurrentSkinInstance) (CurrentSkinPartitionView, error) {
	if s == nil || handle == nil || s.skins[handle] == nil {
		return CurrentSkinPartitionView{}, errors.New("Skin partition handle is outside the applied owner's bank")
	}
	partition := s.skins[handle].partition
	if partition == nil {
		return CurrentSkinPartitionView{}, unsupportedCurrent("raw Skin draw has no current Partition")
	}
	view := CurrentSkinPartitionView{partition: partition}
	if err := view.Admit(); err != nil {
		return CurrentSkinPartitionView{}, err
	}
	return view, nil
}

func (v CurrentSkinPartitionView) Count() int {
	if v.partition == nil {
		return 0
	}
	return len(v.partition.value.Partitions)
}

func (v CurrentSkinPartitionView) Block(index int) (NIFSkinPartitionBlockRaw, error) {
	if v.partition == nil || index < 0 || index >= len(v.partition.value.Partitions) {
		return NIFSkinPartitionBlockRaw{}, unsupportedCurrent("raw Skin draw lacks reached partition block %d", index)
	}
	return v.partition.value.Partitions[index], nil
}

func (v CurrentSkinPartitionView) Resident(index int) (GeometryResident, error) {
	if err := v.Admit(); err != nil {
		return nil, err
	}
	if _, err := v.Block(index); err != nil {
		return nil, err
	}
	if v.partition.resources == nil || index >= len(v.partition.resources.blocks) {
		return nil, unsupportedCurrent("Skin partition has no constructed physical resource slots")
	}
	return v.partition.resources.blocks[index], nil
}

func (v CurrentSkinPartitionView) RetainResident(index int, resident GeometryResident) error {
	old, err := v.Resident(index)
	if err != nil {
		return err
	}
	if resident == nil {
		return errors.New("Skin partition cannot retain a NULL resource")
	}
	if old != nil && old != resident {
		return unsupportedCurrent("Skin partition resource replacement requires actual retirement")
	}
	v.partition.resources.blocks[index] = resident
	return nil
}

func (v CurrentSkinPartitionView) RetainResidents(residents []GeometryResident, attach func(GeometryResident)) error {
	if err := v.Admit(); err != nil {
		return err
	}
	if v.partition.resources == nil || len(residents) == 0 || len(residents) != v.Count() || len(v.partition.resources.blocks) != len(residents) || attach == nil {
		return unsupportedCurrent("Skin descriptor constructor lacks its full physical Partition")
	}
	for index, resident := range residents {
		if resident == nil || v.partition.resources.blocks[index] != nil {
			return unsupportedCurrent("Skin descriptor constructor requires each actual NULL block+28")
		}
	}
	for index, resident := range residents {
		v.partition.resources.blocks[index] = resident
		attach(resident)
	}
	return nil
}
