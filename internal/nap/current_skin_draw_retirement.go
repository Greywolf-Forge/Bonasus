// SPDX-License-Identifier: MIT
package nap

func (l *currentSkinLifetime) beginRendererRetirement(kind string, phase uint8) error {
	if l == nil || l.kind != kind || l.snapshot || !l.terminal || l.retired ||
		l.references != 0 || l.phase != phase || !l.rendererTerminal.Load() {
		return unsupportedCurrent("%s renderer retirement lacks its actual terminal callback", kind)
	}
	l.rendererDrawClosed.Store(true)
	return nil
}

func (r CurrentSkinReference) BeginRendererRetirement() error {
	if r.state == nil {
		return unsupportedCurrent("Skin renderer retirement has no physical owner")
	}
	return r.state.current.beginRendererRetirement("NiSkinInstance", 1)
}

func (r CurrentSkinPartitionReference) BeginRendererRetirement() error {
	if r.state == nil {
		return unsupportedCurrent("Partition renderer retirement has no physical owner")
	}
	return r.state.current.beginRendererRetirement("NiSkinPartition", 0)
}
