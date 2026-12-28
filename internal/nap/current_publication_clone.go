// SPDX-License-Identifier: MIT
package nap

type plotCurrentCloneRequest struct {
	enabled           bool
	clones            int
	capture           *currentShaderRoleCapture
	ordinary          *currentOrdinaryShaderRoleCapture
	plotSourceDraw    bool
	plotSourceDrawErr error
}

type plotCurrentCloneReceipt struct {
	request *plotCurrentCloneRequest
	tree    *CurrentTree
}

func (s *CurrentTree) beginPublicationClone(enabled bool) *plotCurrentCloneRequest {
	if s == nil || s.plotCloneRequest != nil {
		return nil
	}
	request := &plotCurrentCloneRequest{enabled: enabled}
	s.plotCloneRequest = request
	return request
}

func (s *CurrentTree) recordPublicationClone(tree *CurrentTree) {
	if request := s.plotCloneRequest; request != nil && request.ordinary != nil {
		request.ordinary.clones++
	}
	if request := s.plotCloneRequest; request != nil && request.capture != nil {
		request.capture.clones++
	}
	if request := s.plotCloneRequest; request != nil && request.enabled {
		request.clones++
		tree.plotCloneReceipt = &plotCurrentCloneReceipt{request: request, tree: tree}
	}
}

func (s *CurrentTree) consumePublicationClone(request *plotCurrentCloneRequest) bool {
	if s == nil || request == nil || !request.enabled || s.plotCloneReceipt == nil ||
		s.plotCloneReceipt.request != request || s.plotCloneReceipt.tree != s {
		return false
	}
	s.plotCloneReceipt = nil
	return true
}
