package xmlhost

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"bonasusx5/internal/assets"
)

const maxDocumentBytes = 64 << 20

type document struct {
	source       assets.Source
	root         *node
	data, schema string
}

func (d *document) appendExtensions(names []string) error {
	container := strings.TrimPrefix(d.root.tag, "Civ4")
	rowTag := strings.TrimSuffix(container, "s")
	table := childByTag(d.root, container)
	if table == nil || container == d.root.tag || rowTag == container {
		return fmt.Errorf("missing Info table %s", container)
	}
	tail := make(map[string]bool, len(names))
	for _, name := range names {
		tail[name] = true
	}
	var rows, extra []*node
	for _, row := range table.children {
		if row.comment {
			continue
		}
		key := childByTag(row, "Type")
		if row.tag != rowTag || key == nil {
			return fmt.Errorf("invalid %s record", rowTag)
		}
		if tail[strings.TrimSpace(d.data[key.start:key.end])] {
			extra = append(extra, row)
		} else {
			rows = append(rows, row)
		}
	}
	if len(extra) == 0 {
		return nil
	}
	rows = append(rows, extra...)
	for i, old := range table.children {
		if !old.comment {
			table.children[i] = rows[0]
			rows[0].index = i
			rows = rows[1:]
		}
	}
	return nil
}

type sourceDecoder struct {
	*xml.Decoder
	source      io.ReaderAt
	sourceStart int64
}

func (d *sourceDecoder) cdataAt(offset int64) bool {
	const marker = "<![CDATA["
	var prefix [len(marker)]byte
	n, _ := d.source.ReadAt(prefix[:], offset-d.sourceStart)
	return n == len(marker) && string(prefix[:]) == marker
}

func openXML(catalog *assets.Catalog, logical string, cp CodePage) (*sourceDecoder, assets.Source, error) {
	if catalog == nil {
		return nil, assets.Source{}, errors.New("XML requires an asset catalog")
	}
	f, src, err := catalog.Open(logical)
	if err != nil {
		return nil, src, err
	}
	defer f.Close()
	if src.Size > maxDocumentBytes {
		return nil, src, fmt.Errorf("XML document %s exceeds %d byte budget", logical, maxDocumentBytes)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxDocumentBytes+1))
	if err != nil {
		return nil, src, err
	}
	if int64(len(b)) != src.Size {
		return nil, src, fmt.Errorf("XML source size changed while reading %s", logical)
	}
	decoder, err := inputDecoder(b, cp)
	if err != nil {
		return nil, src, fmt.Errorf("%s: %w", logical, err)
	}
	return decoder, src, nil
}

func declaresEncoding(raw []byte) bool {
	if !bytes.HasPrefix(raw, []byte("<?xml")) || len(raw) < 6 || !strings.ContainsRune(" \t\r\n", rune(raw[5])) {
		return false
	}
	end := bytes.Index(raw, []byte("?>"))
	return end < 0 || bytes.Contains(raw[:end], []byte("encoding"))
}

func legacyGameText(raw []byte, cp CodePage) bool {
	if cp == CommonACP {
		return false
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	for {
		token, err := d.Token()
		if err != nil {
			return false
		}
		if root, ok := token.(xml.StartElement); ok {
			return root.Name.Local == "Civ4GameText"
		}
	}
}

func InputDecoder(raw []byte, cp CodePage) (*xml.Decoder, error) {
	d, e := inputDecoder(raw, cp)
	if e != nil {
		return nil, e
	}
	return d.Decoder, nil
}

func inputDecoder(raw []byte, cp CodePage) (*sourceDecoder, error) {
	if !cp.valid() {
		return nil, fmt.Errorf("unsupported SDK code page %d", cp)
	}
	const utf8BOM = "\xef\xbb\xbf"
	bom := bytes.HasPrefix(raw, []byte(utf8BOM))
	raw = bytes.TrimPrefix(raw, []byte(utf8BOM))
	var source interface {
		io.Reader
		io.ReaderAt
	} = bytes.NewReader(raw)

	if !bom && len(raw) > 0 && raw[0] < 128 && useSessionEncoding(raw, cp) {
		decoded, err := cp.Decode(raw)
		if err != nil {
			return nil, err
		}
		source = strings.NewReader(decoded)
	}
	decoder := &sourceDecoder{Decoder: xml.NewDecoder(source), source: source}
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if bom {
			return nil, fmt.Errorf("XML encoding %q conflicts with UTF-8 BOM", label)
		}
		raw, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		var text string
		decoder.sourceStart = decoder.InputOffset()
		switch strings.ToLower(label) {
		case "us-ascii":
			for _, b := range raw {
				if b >= 128 {
					return nil, errors.New("invalid non-ASCII byte in us-ascii XML")
				}
			}
			r := bytes.NewReader(raw)
			decoder.source = r
			return r, nil
		case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
			var out strings.Builder
			for _, b := range raw {
				out.WriteRune(rune(b))
			}
			text = out.String()
		case "windows-1250", "cp1250":
			text, err = Windows1250.Decode(raw)
		case "windows-1252", "cp1252":
			text, err = Windows1252.Decode(raw)
		default:
			return nil, fmt.Errorf("unsupported XML charset %q", label)
		}
		r := strings.NewReader(text)
		decoder.source = r
		return r, err
	}
	return decoder, nil
}

func useSessionEncoding(raw []byte, cp CodePage) bool {
	if !declaresEncoding(raw) {
		return cp != CommonACP || !utf8.Valid(raw)
	}
	return !utf8.Valid(raw) && legacyGameText(raw, cp)
}

func readDocument(catalog *assets.Catalog, logical string, cp CodePage) (document, error) {
	decoder, src, err := openXML(catalog, logical, cp)
	if err != nil {
		return document{}, err
	}
	d := document{source: src}
	var current *node
	var text strings.Builder
	for {
		offset := decoder.InputOffset()
		tok, e := decoder.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return d, fmt.Errorf("%s: %w", logical, e)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{parent: current, tag: t.Name.Local, start: text.Len()}
			if current != nil {
				n.index = len(current.children)
				current.children = append(current.children, n)
				n.preserveSpace = current.preserveSpace
			} else {
				if d.root != nil {
					return d, fmt.Errorf("multiple XML roots in %s", logical)
				}
				d.root = n
				if name, ok := strings.CutPrefix(t.Name.Space, "x-schema:"); ok {
					d.schema, err = relativeXDRSchemaPath(src.Path, name)
					if err != nil {
						return d, err
					}
				}
			}
			switch attribute(t, "http://www.w3.org/XML/1998/namespace", "space") {
			case "preserve":
				n.preserveSpace = true
			case "default":
				n.preserveSpace = false
			}
			current = n
		case xml.EndElement:
			current.end = text.Len()
			current = current.parent
		case xml.CharData:
			if current != nil {
				if d.root.tag == "Civ4GameText" && decoder.cdataAt(offset) {
					current.lexicalContent = true
				}
				text.Write(t)
			} else if len(bytes.TrimSpace(t)) != 0 {
				return d, fmt.Errorf("text outside root in %s", logical)
			}
		case xml.ProcInst:
			if current != nil {
				current.lexicalContent = true
			}
		case xml.Comment:
			if current != nil {
				n := &node{parent: current, index: len(current.children), tag: "#comment", comment: true, commentText: string(t)}
				current.children = append(current.children, n)
			}
		case xml.Directive:
			return d, fmt.Errorf("unsupported XML declaration in %s", logical)
		}
	}
	if d.root == nil {
		return d, fmt.Errorf("empty XML document %s", logical)
	}
	d.data = text.String()
	return d, nil
}

func relativeXDRSchemaPath(documentPath, name string) (string, error) {
	relative := strings.ReplaceAll(name, "\\", "/")
	clean := path.Clean(relative)
	if relative == "" || strings.HasPrefix(relative, "/") || strings.ContainsAny(relative, ":\x00") || clean == "." || clean == ".." {
		return "", fmt.Errorf("invalid relative XDR schema %q", name)
	}
	resolved, err := assets.CleanAssetPath(path.Join(path.Dir(documentPath), relative))
	if err != nil {
		return "", fmt.Errorf("invalid relative XDR schema %q: %w", name, err)
	}
	return resolved, nil
}

const xdr = "urn:schemas-microsoft-com:xml-data"
const dt = "urn:schemas-microsoft-com:datatypes"

func attribute(tag xml.StartElement, namespace, name string) string {
	for _, a := range tag.Attr {
		if a.Name.Space == namespace && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func readTypes(catalog *assets.Catalog, logical string, cp CodePage) (map[string]string, error) {
	decoder, _, err := openXML(catalog, logical, cp)
	if err != nil {
		return nil, err
	}
	types := map[string]string{}
	depth := 0
	rootSeen := false
	element := ""
	declared := map[string]bool{}
	for {
		tok, e := decoder.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, fmt.Errorf("XDR %s: %w", logical, e)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 1:
				if rootSeen || t.Name != (xml.Name{Space: xdr, Local: "Schema"}) {
					return nil, fmt.Errorf("unexpected XDR root in %s", logical)
				}
				rootSeen = true
			case 2:
				element = ""
				if t.Name == (xml.Name{Space: xdr, Local: "ElementType"}) {
					element = attribute(t, "", "name")
					if element == "" || declared[element] {
						return nil, fmt.Errorf("missing or duplicate XDR declaration %q in %s", element, logical)
					}
					declared[element] = true
					if kind := attribute(t, dt, "type"); kind != "" {
						types[element] = kind
					}
				}
			case 3:
				if element != "" && t.Name == (xml.Name{Space: xdr, Local: "datatype"}) {
					kind := attribute(t, dt, "type")
					if kind == "" || types[element] != "" {
						return nil, fmt.Errorf("invalid nested XDR datatype for %q", element)
					}
					types[element] = kind
				}
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) != 0 {
				return nil, fmt.Errorf("text outside XDR root: %s", logical)
			}
		case xml.Directive:
			return nil, fmt.Errorf("unsupported XDR declaration: %s", logical)
		}
	}
	if !rootSeen {
		return nil, fmt.Errorf("empty XDR schema %s", logical)
	}
	return types, nil
}
