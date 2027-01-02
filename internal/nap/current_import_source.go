// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) SourceModelPath() string {
	if i == nil || i.rig == nil {
		return ""
	}
	return i.rig.sourcePath
}

func (i *CurrentImport) PhysicalSource() bool { return i != nil && i.physicalSource }

func (i *CurrentImport) SourceFooter() []int32 {
	if i == nil || i.rig == nil || i.rig.geometry == nil {
		return nil
	}
	roots := i.rig.geometry.Walk.Roots
	result := make([]int32, len(roots))
	for j, r := range roots {
		result[j] = r.Value
	}
	return result
}
