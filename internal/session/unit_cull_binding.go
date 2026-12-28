//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

type unitCullBinding struct {
	imported unitSubFrozen
	source   string
}

func (sub *unitSubRuntime) cullImports(shadow bool) []unitSubFrozen {
	if shadow {
		return []unitSubFrozen{{origin: sub.shadowOrigin, file: sub.art.shadow, reference: sub.shadowReference}}
	}
	imports := []unitSubFrozen{{origin: sub.origin, file: sub.file, reference: sub.sourceReference}}
	imports = append(imports, sub.frozen...)
	for _, attachment := range sub.metadata.BorrowAttachments() {
		if attachment.Origin != nil {
			imports = append(imports, unitSubFrozen{origin: attachment.Origin, file: attachment.Info.Path, reference: attachment.Reference})
		}
	}
	return imports
}

func (sub *unitSubRuntime) bindCullImport(root int, shadow bool, item nap.CurrentDrawObject, identity nap.CurrentImportIdentity, imports []unitSubFrozen) (unitCullBinding, error) {
	var binding unitSubFrozen
	for _, imported := range imports {
		if imported.origin != nil && imported.origin.Identity() == identity {
			binding = imported
			break
		}
	}
	reason := ""
	source := ""
	if binding.origin == nil {
		reason = "missing-acquired-identity"
	} else if binding.origin.Tree() != sub.owner.tree {
		reason = "binding-tree-mismatch"
	} else {
		source = binding.origin.SourceModelPath()
		if source != item.Source {
			reason = "logical-source-mismatch"
		}
	}
	if reason != "" {
		return unitCullBinding{}, sub.cullImportFailure(root, shadow, item, identity, imports, reason)
	}
	return unitCullBinding{imported: binding, source: source}, nil
}

func (sub *unitSubRuntime) cullImportFailure(root int, shadow bool, item nap.CurrentDrawObject, identity nap.CurrentImportIdentity, imports []unitSubFrozen, reason string) error {
	var candidates strings.Builder
	for index, imported := range imports {
		if index != 0 {
			candidates.WriteString("; ")
		}
		sameIdentity, sameTree, source := false, false, ""
		if imported.origin != nil {
			sameIdentity = imported.origin.Identity() == identity
			sameTree = imported.origin.Tree() == sub.owner.tree
			source = imported.origin.SourceModelPath()
		}
		fmt.Fprintf(&candidates, "{index=%d origin_nil=%t identity_match=%t tree_match=%t caller_source=%q import_source=%q acquired_layer=%q acquired_path=%q}",
			index, imported.origin == nil, sameIdentity, sameTree, imported.file,
			source, imported.reference.Source.Layer, imported.reference.Source.Path)
	}
	return fmt.Errorf("Unit cull output has no matching acquired import/source: reason=%s serial=%d generation=%d incarnation=%d frame=%d sub=%d root=%d shadow=%t view_import=%d view_root=%d object=%d source=%q candidates=[%s]",
		reason, sub.owner.serial, sub.owner.generation, sub.owner.incarnation,
		sub.owner.frame, sub.ordinal, root, shadow, item.View.Import, item.View.Root,
		item.Object, item.Source, candidates.String())
}
