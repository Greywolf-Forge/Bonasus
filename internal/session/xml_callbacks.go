//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "xml_callbacks.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime/cgo"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

type xmlService struct {
	define           *defineQuery
	defineTypes      map[string]string
	art              *artOwner
	readingArt       bool
	codePage         xmlhost.CodePage
	infoFamilies     map[string]string
	actionExtensions map[string][]string
	basicFamilies    map[string]struct{}
	admittingInfos   bool
	trace            io.Writer
	catalog          *assets.Catalog
	admit            func(*xmlhost.Cursor) error
	open             map[cgo.Handle]struct{}
	sources          []assets.Source
	messages         []string
	err              error
}
type xmlCursor struct {
	requestedName string
	owner         *services
	xmlhost.Cursor
}

func (s *xmlService) fail(e error) {
	if s.err == nil {
		if s.trace != nil {
			fmt.Fprintln(s.trace, "host XML:", e)
		}
		s.err = e
	}
}
func truth(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

//export x5_xml_create
func x5_xml_create(token C.uintptr_t) C.uintptr_t {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed || h.catalog == nil {
		return 0
	}
	v := cgo.NewHandle(&xmlCursor{owner: h})
	if h.open == nil {
		h.open = make(map[cgo.Handle]struct{})
	}
	h.open[v] = struct{}{}
	return C.uintptr_t(v)
}

//export x5_xml_destroy
func x5_xml_destroy(token C.uintptr_t) {
	handle := cgo.Handle(token)
	c := handle.Value().(*xmlCursor)
	delete(c.owner.open, handle)
	c.Reset()
	handle.Delete()
}

//export x5_xml_op
func x5_xml_op(token C.uintptr_t, op C.int, arg *C.char) C.int {
	c := cgo.Handle(token).Value().(*xmlCursor)
	if c.owner.tid != platform.ThreadID() || c.owner.closed {
		return -1
	}
	var count int
	switch op {
	case C.X5_LOAD:
		name := C.GoString(arg)
		if err := c.LoadInfo(c.owner.catalog, name, c.owner.codePage, c.owner.actionExtensions); err != nil {
			c.owner.fail(fmt.Errorf("load %q: %w", name, err))
			return -1
		}
		if c.owner.admit != nil {
			if err := c.owner.admit(&c.Cursor); err != nil {
				c.owner.fail(fmt.Errorf("admit %q: %w", name, err))
				c.Reset()
				return -1
			}
		}
		c.owner.sources = append(c.owner.sources, c.Source)
		return 1
	case C.X5_LOCATE:
		return c.locate(C.GoString(arg))
	case C.X5_NEXT:
		return truth(c.Next())
	case C.X5_PREV:
		return truth(c.Prev())
	case C.X5_CHILD:
		return truth(c.Child())
	case C.X5_PARENT:
		return truth(c.Parent())
	case C.X5_CHILD_BY_TAG:
		if c.owner.messagesText != nil {
			return truth(c.GameTextChild(C.GoString(arg)))
		}
		return truth(c.ChildByTag(C.GoString(arg)))
	case C.X5_IS_COMMENT:
		return truth(c.IsComment())
	case C.X5_CHILD_COUNT:
		count = c.NumChildren()
	case C.X5_SIBLING_COUNT:
		count = c.NumSiblings()
	case C.X5_FIRST_BY_TAG:
		return truth(c.FirstSiblingByTag(C.GoString(arg)))
	case C.X5_NEXT_BY_TAG:
		return truth(c.NextSiblingByTag(C.GoString(arg)))
	case C.X5_CHILDREN_BY_TAG:
		count = c.ChildrenByTag(C.GoString(arg))
	case C.X5_ELEMENTS_BY_TAG:
		count = c.ElementsByTag(C.GoString(arg))
	case C.X5_MAP_CHILDREN:
		c.MapChildren()
		return 1
	default:
		c.owner.fail(fmt.Errorf("unknown XML operation %d", op))
		return -1
	}
	if count > math.MaxInt32 {
		c.owner.fail(errors.New("XML count exceeds SDK int32"))
		return -1
	}
	return C.int(count)
}

//export x5_xml_string
func x5_xml_string(token C.uintptr_t, kind C.int) *C.char {
	c := cgo.Handle(token).Value().(*xmlCursor)
	var s string
	switch kind {
	case C.X5_TEXT:
		var err error
		s, err = c.SDKString()
		if err == nil {
			err = admitArtString(c, s)
		}
		if err != nil {
			c.owner.fail(fmt.Errorf("%s <%s>: %w", c.Source.Path, c.Tag(), err))
			return nil
		}
		if query := c.owner.define; query != nil {
			c.requestedName = ""
			if _, wanted := query.types[s]; wanted {
				c.requestedName = s
			}
		}
	case C.X5_DATATYPE:
		var err error
		s, err = c.DataType()
		if err != nil {
			c.owner.fail(err)
			return nil
		}
		if query := c.owner.define; query != nil && c.requestedName != "" {

			switch s {
			case "int", "float", "boolean":
				query.types[c.requestedName] = s
			default:
				query.types[c.requestedName] = "string"
			}
			c.requestedName = ""
		}
	case C.X5_TAG:
		s = c.Tag()
	case C.X5_RAW_TEXT:
		if c.owner.messagesText != nil {
			s = c.GameTextValue()
		} else {
			s = c.RawText()
		}
	default:
		c.owner.fail(fmt.Errorf("unknown XML string type %d", kind))
		return nil
	}
	if strings.IndexByte(s, 0) >= 0 {
		c.owner.fail(errors.New("NUL in XML string"))
		return nil
	}
	return C.CString(s)
}

//export x5_xml_number
func x5_xml_number(token C.uintptr_t, kind C.int, integral *C.int64_t, floating *C.double) C.int {
	c := cgo.Handle(token).Value().(*xmlCursor)
	var err error
	switch kind {
	case C.X5_INT:
		var v int32
		v, err = c.Int()
		*integral = C.int64_t(v)
	case C.X5_UINT:
		var v uint32
		v, err = c.Uint()
		*integral = C.int64_t(v)
	case C.X5_BOOL:
		var v bool
		v, err = c.Bool()
		*integral = C.int64_t(truth(v))
	case C.X5_FLOAT:
		var v float32
		v, err = c.Float()
		*floating = C.double(v)
	default:
		err = fmt.Errorf("unknown XML numeric type %d", kind)
	}
	if err != nil {
		c.owner.fail(fmt.Errorf("XML value at %q: %w", c.Tag(), err))
		return 0
	}
	return 1
}

//export x5_sdk_message
func x5_sdk_message(token C.uintptr_t, title, body *C.char, modal C.int) {
	h := cgo.Handle(token).Value().(*services)
	_ = h.emitSDKMessage(C.GoString(title), C.GoString(body), modal != 0)
}

//export x5_host_modular
func x5_host_modular(token C.uintptr_t) C.int {
	h := cgo.Handle(token).Value().(*services)
	return truth(h.catalog != nil && h.catalog.ModularXML())
}

//export x5_enum_files
func x5_enum_files(token C.uintptr_t, pattern *C.char, length *C.size_t) *C.char {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed || h.catalog == nil || pattern == nil || length == nil {
		h.fail(errors.New("SDK enumeration outside active asset profile"))
		return nil
	}
	files, err := h.catalog.Enumerate(C.GoString(pattern))
	if err != nil {
		h.fail(err)
		return nil
	}
	var names strings.Builder
	for _, name := range files {

		if len("LoadCivXml ()")+len(name) >= 256 {
			h.fail(fmt.Errorf("filename exceeds original SDK XML log field: %q", name))
			return nil
		}
		names.WriteString(name)
		names.WriteByte(0)
	}
	*length = C.size_t(names.Len())
	return C.CString(names.String())
}
