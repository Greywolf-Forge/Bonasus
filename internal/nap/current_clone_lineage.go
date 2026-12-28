// SPDX-License-Identifier: MIT
package nap

type currentCloneLineage struct {
	source, tree *CurrentTree
	origins      map[*CurrentImport]*CurrentImport
	animation    *currentAnimationSnapshot
}

type plotCurrentSourceLineage struct {
	owner       *PlotMetadata
	publication *plotCurrentPublication
	copy        *currentCloneLineage
	revision    uint64
	busy        bool
	failed      error
}
