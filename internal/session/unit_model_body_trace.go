//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"bonasusx5/internal/nap"
)

type unitModelAttachmentObservation struct {
	Attachment          nap.CurrentAttachment
	Parent              int
	ParentKnown         bool
	LocalScaleBits      uint32
	LocalKnown          bool
	ReferenceCount      uint32
	ReferenceCountKnown bool
	SourceModelPath     string
	SourceImportKnown   bool
	ObservationError    string
}

type unitModelBodyTrace struct {
	unitModelCallIdentity
	Tree, File                               string
	SourceReference                          nap.AssetRef
	WalkRoot, Root                           int
	TraceElapsedNS                           int64
	MetadataComplete, BodyCallComplete       bool
	ModelOutputPresent, ModelArgumentPresent bool
	AttachmentsBefore, AttachmentsAfter      int
	Attachments                              []unitModelAttachmentObservation
	Error, ObservationError                  string
	CleanupHandlePresent                     bool
}

func (sub *unitSubRuntime) beginUnitBodyMetadataTrace(q unitSubQueries) func(bool, bool, error) {
	if sub == nil || sub.owner == nil || sub.owner.tree == nil || q.host == nil || q.body == nil {
		return nil
	}
	tree, root := sub.owner.tree, sub.root
	before := len(tree.Attachments())
	identity := unitModelCallIdentity{
		Unit: q.body.Unit, Incarnation: sub.owner.incarnation,
		Serial: sub.owner.serial, Generation: sub.owner.generation, MemberOrdinal: sub.ordinal,
	}
	return func(metadataComplete, bodyComplete bool, cause error) {
		o := unitModelBodyTrace{
			unitModelCallIdentity: identity,
			Tree:                  fmt.Sprintf("%p", tree), File: sub.file, SourceReference: sub.sourceReference,
			WalkRoot: root, Root: sub.root, TraceElapsedNS: time.Since(unitModelCallEpoch).Nanoseconds(),
			MetadataComplete: metadataComplete, BodyCallComplete: bodyComplete,
			ModelOutputPresent:   sub.modelOutput != nil,
			ModelArgumentPresent: !sub.modelArgument.Borrow().IsNull(),
			AttachmentsBefore:    before,
		}
		if frame := q.host.unitFrame.activeFrame; frame != nil {
			o.FrameKnown, o.FrameIncarnation, o.FrameOrdinal = true, frame.Incarnation, frame.Ordinal
		}
		if cause != nil {
			o.Error = cause.Error()
			var cleanup interface{ FinishCleanup() error }
			o.CleanupHandlePresent = errors.As(cause, &cleanup)
		}
		rows := tree.Attachments()
		o.AttachmentsAfter = len(rows)
		if len(rows) < before {
			o.ObservationError = "ATTACH observation prefix shrank during one metadata call"
		} else {
			imports := tree.Imports()
			for _, row := range rows[before:] {
				a := unitModelAttachmentObservation{Attachment: row, Parent: -1}

				a.Attachment.Origin = nil
				var failures []error
				if parent, err := tree.Parent(row.Root); err != nil {
					failures = append(failures, err)
				} else {
					a.Parent, a.ParentKnown = parent, true
				}
				if local, err := tree.Local(row.Root); err != nil {
					failures = append(failures, err)
				} else {
					a.LocalScaleBits, a.LocalKnown = math.Float32bits(local.Scale), true
				}

				matches := 0
				var matched *nap.CurrentImport
				for _, origin := range imports {
					if origin != nil && origin.Tree() == tree && origin.Root() == row.Root {
						matches++
						matched = origin
					}
				}
				switch {
				case matches != 1:
					failures = append(failures, fmt.Errorf("ATTACH root has %d matching physical imports", matches))
				case matched != row.Origin:
					failures = append(failures, errors.New("ATTACH origin differs from the physical import at its root"))
				default:
					a.SourceModelPath, a.SourceImportKnown = matched.SourceModelPath(), true
				}
				if err := errors.Join(failures...); err != nil {
					a.ObservationError = err.Error()
				}
				o.Attachments = append(o.Attachments, a)
			}
		}
		if line, err := json.Marshal(o); err == nil {
			fmt.Fprintf(os.Stderr, "X5_UNIT_MODEL_BODY %s\n", line)
		}
	}
}
