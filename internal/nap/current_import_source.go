// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) SourceModelPath() string {
	if i == nil || i.rig == nil {
		return ""
	}
	return i.rig.sourcePath
}

func (i *CurrentImport) PhysicalSource() bool { return i != nil && i.physicalSource }
