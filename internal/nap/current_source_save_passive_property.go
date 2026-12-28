// SPDX-License-Identifier: MIT
package nap

func currentSourcePassivePropertyFlags(p *currentPropertyLifetime, expectedKind string) (uint16, error) {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return 0, err
	}
	if p.kind != expectedKind {
		return 0, unsupportedCurrent("SOURCE passive Property Save lost its physical %s receiver", expectedKind)
	}
	switch expectedKind {
	case "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiShadeProperty",
		"NiZBufferProperty", "NiVertexColorProperty":
		return p.flags, nil
	default:
		return 0, unsupportedCurrent("SOURCE passive Property Save reached an unqualified family %s", expectedKind)
	}
}

func (s *currentSourceStream) savePassiveProperty(p *currentPropertyLifetime, expectedKind string) error {
	if err := s.savePropertyObjectNET(p); err != nil {
		return err
	}
	flags, err := currentSourcePassivePropertyFlags(p, expectedKind)
	if err != nil {
		return err
	}
	if err := s.saveU16(flags); err != nil {
		return err
	}
	switch expectedKind {
	case "NiZBufferProperty":
		flags, err = currentSourcePassivePropertyFlags(p, expectedKind)
		if err != nil {
			return err
		}
		return s.saveU32((uint32(byte(flags)) >> 2) & 7)
	case "NiVertexColorProperty":
		flags, err = currentSourcePassivePropertyFlags(p, expectedKind)
		if err != nil {
			return err
		}
		if err := s.saveU32((uint32(byte(flags)) >> 3) & 7); err != nil {
			return err
		}
		flags, err = currentSourcePassivePropertyFlags(p, expectedKind)
		if err != nil {
			return err
		}
		return s.saveU32(uint32(byte(flags)) & 7)
	default:
		return nil
	}
}
