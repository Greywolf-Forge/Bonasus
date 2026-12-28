// SPDX-License-Identifier: MIT
package nap

type CurrentNativeCloneError struct {
	cause          error
	prefix         *CurrentImport
	context        *nativeInlineCopy
	sequencePrefix *currentControllerSequence
}

func (e *CurrentNativeCloneError) Error() string {
	if e == nil || e.cause == nil {
		return "native CURRENT copy stopped"
	}
	return e.cause.Error()
}
func (e *CurrentNativeCloneError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
func (e *CurrentNativeCloneError) Prefix() *CurrentImport {
	if e == nil {
		return nil
	}
	return e.prefix
}

func (e *CurrentNativeCloneError) SequencePrefix() CurrentControllerSequenceReference {
	if e == nil {
		return CurrentControllerSequenceReference{}
	}
	return CurrentControllerSequenceReference{sequence: e.sequencePrefix}
}
