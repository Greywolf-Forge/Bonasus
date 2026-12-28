// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"fmt"
	"strings"
)

type currentKFMResourceBuffer struct {
	storage  []byte
	released bool
}

type currentKFMResourceQuery struct {
	tool        *currentKFMTool
	action      *currentKFMAction
	token       string
	tokenOffset int
	scratch     [260]byte
	separator   int
	phase       string
	size        uint32
	allocation  *currentKFMResourceBuffer
}

func (r CurrentKFMReference) CurrentKFResource(id uint16) (string, bool, error) {
	return r.CurrentKFResource32(uint32(id))
}

func (r CurrentKFMReference) CurrentKFResource32(id uint32) (string, bool, error) {
	p := r.tool
	if p == nil || p.life.snapshot || p.life.terminal || !p.loaded {
		return "", false, unsupportedCurrent("KFM resource query requires a completed live physical Tool")
	}
	return p.currentKFResource(id, false)
}

func (r CurrentKFMReference) CurrentKFResourceSnapshot(id uint16) (string, bool, error) {
	return r.CurrentKFResourceSnapshot32(uint32(id))
}

func (r CurrentKFMReference) CurrentKFResourceSnapshot32(id uint32) (string, bool, error) {
	p := r.tool
	if p == nil || !p.life.snapshot || p.life.terminal || !p.loaded {
		return "", false, unsupportedCurrent("KFM snapshot resource query requires a completed detached Tool")
	}
	return p.currentKFResource(id, true)
}

func (p *currentKFMTool) currentKFResource(id uint32, snapshot bool) (string, bool, error) {
	if p.resourceQuery != nil {
		return "", false, unsupportedCurrent("KFM resource query is stopped at %s", p.resourceQuery.phase)
	}
	n := p.actions.get(id)
	if n == nil || n.value == nil {
		return "", false, nil
	}
	a := n.value
	if a.terminal || a.retired {
		return "", false, unsupportedCurrent("KFM resource query reached a released action")
	}
	if !a.file.present {
		return "", false, nil
	}
	if a.file.released {
		return "", false, unsupportedCurrent("KFM resource query reached a released filename")
	}
	return p.currentResource(sourceCString(a.file.value), a, snapshot)
}

func (p *currentKFMTool) currentResource(token string, action *currentKFMAction, snapshot bool) (string, bool, error) {
	if strings.IndexByte(token, ':') >= 0 || strings.HasPrefix(token, `\\`) {
		return token, true, nil
	}
	if !p.basePath.present {
		return "", false, nil
	}
	if p.basePath.released {
		return "", false, unsupportedCurrent("KFM resource query reached a released base path")
	}
	f := &currentKFMResourceQuery{tool: p, action: action, token: token, phase: "KF resource: prepare base path"}
	p.resourceQuery = f
	for {
		done, err := f.stepInProfile(snapshot)
		if err != nil {
			return "", false, fmt.Errorf("CURRENT KFM resource query stopped at %s: %w", f.phase, err)
		}
		if done {
			return p.resourcePath.value, true, nil
		}
	}
}

func (f *currentKFMResourceQuery) base() []byte {
	return f.scratch[:bytes.IndexByte(f.scratch[:], 0)]
}

func (f *currentKFMResourceQuery) step() (bool, error) {
	if f == nil || f.tool == nil || f.tool.life.snapshot || f.tool.life.terminal || f.tool.resourceQuery != f {
		return false, unsupportedCurrent("KFM resource-query frame has no live receiver")
	}
	return f.stepInProfile(false)
}

func (f *currentKFMResourceQuery) stepInProfile(snapshot bool) (bool, error) {
	if f == nil || f.tool == nil || f.tool.life.snapshot != snapshot || f.tool.life.terminal || f.tool.resourceQuery != f {
		return false, unsupportedCurrent("KFM resource-query frame has no matching execution profile")
	}
	p := f.tool
	switch f.phase {
	case "KF resource: prepare base path":
		base := sourceCString(p.basePath.value)
		copy(f.scratch[:259], base)
		f.scratch[min(len(base), 259)] = 0
		f.scratch[259] = 0
		f.phase = "KF resource: find parent"
	case "KF resource: find parent":
		if !strings.Contains(f.token[f.tokenOffset:], `..\`) {
			f.phase = "KF resource: release previous path"
			return false, nil
		}
		f.tokenOffset += 3
		base := f.base()
		f.separator = bytes.LastIndexByte(base, '\\')
		if f.separator >= 0 && f.separator == len(base)-1 && len(base) > 3 {
			f.scratch[f.separator] = 0
			f.separator = bytes.LastIndexByte(f.base(), '\\')
		}
		f.phase = "KF resource: terminate parent"
	case "KF resource: terminate parent":
		if f.separator < 0 {
			return false, unsupportedCurrent("KFM parent traversal reaches the native NULL+1 write")
		}
		f.scratch[f.separator+1] = 0
		f.phase = "KF resource: find parent"
	case "KF resource: release previous path":
		if err := p.resourcePath.release(); err != nil {
			return false, err
		}

		f.phase = "KF resource: measure path"
	case "KF resource: measure path":
		size := uint64(len(f.base())) + uint64(len(f.token)-f.tokenOffset) + 1
		if size > uint64(^uint32(0)) {
			return false, unsupportedCurrent("KFM resource size reaches unqualified native32 wrap")
		}
		f.size = uint32(size)
		f.phase = "KF resource: allocate path"
	case "KF resource: allocate path":
		f.allocation = &currentKFMResourceBuffer{storage: make([]byte, int(f.size))}
		f.phase = "KF resource: store path"
	case "KF resource: store path":
		p.resourcePath = currentKFMString{present: true, buffer: f.allocation}
		f.phase = "KF resource: copy base"
	case "KF resource: copy base":
		buffer := p.resourcePath.buffer.storage
		base := f.base()
		copy(buffer, base)
		buffer[len(base)] = 0
		buffer[f.size-1] = 0
		p.resourcePath.value = string(base)
		f.phase = "KF resource: append token"
	case "KF resource: append token":
		buffer := p.resourcePath.buffer.storage
		copy(buffer[len(f.base()):], f.token[f.tokenOffset:])
		buffer[f.size-1] = 0
		p.resourcePath.value = string(buffer[:len(buffer)-1])
		f.phase = "KF resource: return path"
	case "KF resource: return path":
		p.resourceQuery = nil
		return true, nil
	default:
		return false, unsupportedCurrent("KFM resource query has an unknown reached phase %q", f.phase)
	}
	return false, nil
}
