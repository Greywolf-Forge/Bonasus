// SPDX-License-Identifier: MIT
package nap

type currentAssetNameRequest struct {
	owner currentNameOwner
	phase string
}
type currentAssetNameRequestError struct {
	cause   error
	request *currentAssetNameRequest
}

func (e *currentAssetNameRequestError) Error() string { return e.cause.Error() }
func (e *currentAssetNameRequestError) Unwrap() error { return e.cause }
func retainCurrentAssetNameRequest(cause error, request *currentAssetNameRequest) error {
	switch e := cause.(type) {
	case *CurrentAssetCleanupError:
		e.nameRequests = append(e.nameRequests, request)
		return e
	case *CurrentAssetPreparationRefusal:
		e.nameRequests = append(e.nameRequests, request)
		return e
	default:
		return &currentAssetNameRequestError{cause: cause, request: request}
	}
}
