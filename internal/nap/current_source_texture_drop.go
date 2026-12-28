// SPDX-License-Identifier: MIT
package nap

func (r CurrentSourceTextureReference) DropPixelData() error {
	source, err := r.live()
	if err != nil {
		return err
	}
	return source.dropPixels()
}
