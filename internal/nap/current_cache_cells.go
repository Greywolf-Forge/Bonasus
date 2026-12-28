// SPDX-License-Identifier: MIT
package nap

type currentAssetsCacheCell struct {
	key        string
	keyPresent bool
	linked     bool
	recycled   bool
	next       *currentAssetsCacheCell
	av         *CurrentAVSlot
	kf         *CurrentControllerSequenceSlot
}

func (a *CurrentAssets) publishAVCacheCell(key string, slot *CurrentAVSlot) *currentAssetsCacheCell {
	a.cachedAVCount++
	return &currentAssetsCacheCell{key: key, keyPresent: true, linked: true, av: slot}
}

func (a *CurrentAssets) publishKFCacheCell(key string, slot *CurrentControllerSequenceSlot) *currentAssetsCacheCell {
	a.cachedKFCount++
	return &currentAssetsCacheCell{key: key, keyPresent: true, linked: true, kf: slot}
}

func (a *CurrentAssets) recycleCacheCell(cell *currentAssetsCacheCell) {
	a.issuer.profileMu.Lock()
	cell.next = a.issuer.cacheFreeCells
	cell.key, cell.keyPresent = "", false
	cell.av, cell.kf = nil, nil
	cell.linked, cell.recycled = false, true
	a.issuer.cacheFreeCells = cell
	a.issuer.profileMu.Unlock()
}

func (a *CurrentAssets) retireReleasedAVCacheCell(cell *currentAssetsCacheCell) {
	if cell == nil {
		return
	}
	a.recycleCacheCell(cell)
	a.cachedAVCount--
}

func (a *CurrentAssets) retireReleasedKFCacheCell(cell *currentAssetsCacheCell) {
	if cell == nil {
		return
	}
	a.recycleCacheCell(cell)
	a.cachedKFCount--
}
