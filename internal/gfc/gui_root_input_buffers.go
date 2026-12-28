package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/processinput"
)

var (
	ErrGUIInputAdapter = errors.New("current GUI input accessor has no owned physical GUI buffers")
	ErrGUIInputIndex   = errors.New("processed GUI input index is outside the current vector")
)

type GUIRootInputBuffers struct {
	incoming  []processinput.Record
	processed []processinput.Record
}

func (b *GUIRootInputBuffers) Append(record processinput.Record) {
	b.incoming = append(b.incoming, record)
}
func (b *GUIRootInputBuffers) IncomingCount() int  { return len(b.incoming) }
func (b *GUIRootInputBuffers) ProcessedCount() int { return len(b.processed) }
func (b *GUIRootInputBuffers) ProcessedRecord(index int) (processinput.Record, error) {
	if index < 0 || index >= len(b.processed) {
		return processinput.Record{}, fmt.Errorf("%w: %d of %d", ErrGUIInputIndex, index, len(b.processed))
	}
	return b.processed[index], nil
}

func (b *GUIRootInputBuffers) Prepare() {
	if len(b.incoming) == 0 {
		b.processed = nil
	} else {
		if cap(b.processed) < len(b.incoming) {
			b.processed = make([]processinput.Record, len(b.incoming))
		} else {
			b.processed = b.processed[:len(b.incoming)]
		}
		copy(b.processed, b.incoming)
	}
	b.incoming = nil
}

func (b *GUIRootInputBuffers) Discard() {
	b.incoming = nil
	b.processed = nil
}
