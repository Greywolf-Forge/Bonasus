// SPDX-License-Identifier: MIT
package native32

func (a *Allocation) CopyFrom(dstOffset int, source *Allocation, sourceOffset, size int) error {
	if err := a.checkedRange(dstOffset, size); err != nil {
		return err
	}
	if err := source.checkedRange(sourceOffset, size); err != nil {
		return err
	}
	copy(a.mapping[dstOffset:dstOffset+size], source.mapping[sourceOffset:sourceOffset+size])
	copy(a.known[dstOffset:dstOffset+size], source.known[sourceOffset:sourceOffset+size])
	return nil
}
