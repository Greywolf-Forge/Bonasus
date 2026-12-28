// SPDX-License-Identifier: MIT
package fstring

func NewNativeWideOwner() (*WideOwner, error) { return NewWideOwner(allocateNative) }
