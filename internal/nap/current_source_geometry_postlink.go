// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *currentSourceStream) postLinkGeometryRecord(origin *CurrentImport, record int) error {
	node := s.records[record].av
	if node == nil || node.geometry == nil || node.shader == nil {
		return nil
	}
	if s.postLinkShader != nil {
		return errors.New("SOURCE Geometry PostLink still owns an unfinished call frame")
	}
	descriptor := node.shader
	if err := retainCurrentGeometryShader(descriptor); err != nil {
		return err
	}
	s.postLinkShader = descriptor
	if s.assets != nil {
		if err := s.assets.postLinkGeometryShaderRecord(origin, record, descriptor); err != nil {
			return err
		}
		if s.assets.extendedNAP != nil && node.shader != nil && !node.shader.descriptor && node.skin != nil {
			if err := s.extendShaderSkin(origin.tree, record, node); err != nil {
				return err
			}
		}
	}
	return s.releasePostLinkShader()
}

func (s *currentSourceStream) releasePostLinkShader() error {
	if s == nil || s.postLinkShader == nil {
		return nil
	}

	if s.assets != nil && s.assets.shaderFactory != nil {
		factory := s.assets.shaderFactory
		if frame := factory.assignment; frame != nil {
			for _, record := range s.records {
				if record.av == frame.node {
					if err := factory.abandonGeometryAssignment(frame.node); err != nil {
						return err
					}
					break
				}
			}
		}
	}
	if err := releaseCurrentGeometryShader(s.postLinkShader); err != nil {
		return err
	}
	s.postLinkShader = nil
	return nil
}
