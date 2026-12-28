// SPDX-License-Identifier: MIT
package nap

type CurrentSourceRecordPostLinker interface {
	PostLinkSourceRecord(*CurrentImport, int, uint32) error
}

type currentSourceRuntimePostLinkFrame struct {
	cause   error
	origin  *CurrentImport
	record  int
	version uint32
}

func (e *currentSourceRuntimePostLinkFrame) Error() string { return e.cause.Error() }
func (e *currentSourceRuntimePostLinkFrame) Unwrap() error { return e.cause }

func (s *currentSourceStream) postLinkRuntimeRecord(origin *CurrentImport, record int) error {
	if s.postLinkRuntime != nil {
		return s.postLinkRuntime
	}
	if origin == nil {
		return nil
	}
	runtime, ok := origin.runtime.(CurrentSourceRecordPostLinker)
	if !ok {
		return nil
	}
	if err := runtime.PostLinkSourceRecord(origin, record, s.version); err != nil {
		s.postLinkRuntime = &currentSourceRuntimePostLinkFrame{
			cause: err, origin: origin, record: record, version: s.version,
		}
		return s.postLinkRuntime
	}
	return nil
}
