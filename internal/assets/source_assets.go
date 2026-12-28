// SPDX-License-Identifier: MIT
package assets

import "os"

func MountSourceAssets(directory string) (*Catalog, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	c := &Catalog{layers: []layer{{
		name: "SourceAssets", root: root, retailRoot: "assets\\",
		packs: make(map[string]packed),
	}}}
	if err := c.layers[0].indexFiles(); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}
