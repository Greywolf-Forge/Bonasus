package lsystem

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

const (
	CityLSystemVirtualPath = "XML/Buildings/CIV4CityLSystem.xml"
	PlotLSystemVirtualPath = "XML/Buildings/CIV4PlotLSystem.xml"
)

type XMLDocumentSource struct {
	assets.Source
	SHA256 string `json:"sha256"`
}

type LSystemSourceElement struct {
	XMLName    xml.Name               `json:"name"`
	Attributes []xml.Attr             `xml:",any,attr" json:"attributes,omitempty"`
	Text       string                 `xml:",chardata" json:"text,omitempty"`
	Children   []LSystemSourceElement `xml:",any" json:"children,omitempty"`
}

func (e LSystemSourceElement) SourceAttribute(name string) (string, bool) {
	for _, a := range e.Attributes {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

type LSystemSourceDocument struct {
	Source XMLDocumentSource    `json:"source"`
	Root   LSystemSourceElement `json:"root"`
}

func Read(catalog *assets.Catalog, virtualPath string, cp xmlhost.CodePage) (LSystemSourceDocument, error) {
	var root LSystemSourceElement
	source, err := loadWholeXMLDocument(catalog, virtualPath, &root, cp)
	if err != nil {
		return LSystemSourceDocument{}, err
	}
	if root.XMLName.Local != "LSystemInfos" {
		return LSystemSourceDocument{}, fmt.Errorf("%s: expected LSystemInfos, got %q", virtualPath, root.XMLName.Local)
	}
	return LSystemSourceDocument{Source: source, Root: root}, nil
}

func loadWholeXMLDocument(catalog *assets.Catalog, virtualPath string, target any, cp xmlhost.CodePage) (XMLDocumentSource, error) {
	if catalog == nil {
		return XMLDocumentSource{}, fmt.Errorf("nil Civ IV VFS")
	}
	file, resolved, err := catalog.Open(virtualPath)
	if err != nil {
		return XMLDocumentSource{}, err
	}
	data, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil {
		return XMLDocumentSource{}, fmt.Errorf("read %s from %s: %w", resolved.Path, resolved.Layer, readErr)
	}
	if int64(len(data)) != resolved.Size {
		return XMLDocumentSource{}, fmt.Errorf("L-system source size changed for %s", resolved.Path)
	}
	if closeErr != nil {
		return XMLDocumentSource{}, closeErr
	}

	decoder, err := xmlhost.InputDecoder(data, cp)
	if err != nil {
		return XMLDocumentSource{}, err
	}
	var start *xml.StartElement
	for start == nil {
		token, err := decoder.Token()
		if err != nil {
			return XMLDocumentSource{}, fmt.Errorf("decode %s from %s: %w", resolved.Path, resolved.Layer, err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			start = &t
		case xml.Comment, xml.ProcInst, xml.Directive:
		case xml.CharData:
			if strings.TrimSpace(string(t)) != "" {
				return XMLDocumentSource{}, fmt.Errorf("unexpected text before root in %s", resolved.Path)
			}
		default:
			return XMLDocumentSource{}, fmt.Errorf("unexpected content before root in %s", resolved.Path)
		}
	}
	if err := decoder.DecodeElement(target, start); err != nil {
		return XMLDocumentSource{}, fmt.Errorf("decode %s from %s: %w", resolved.Path, resolved.Layer, err)
	}

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return XMLDocumentSource{}, fmt.Errorf("decode trailing %s: %w", resolved.Path, err)
		}
		switch t := token.(type) {
		case xml.Comment, xml.ProcInst:
		case xml.CharData:
			if strings.TrimSpace(string(t)) == "" {
				continue
			}
			return XMLDocumentSource{}, fmt.Errorf("unexpected text after root in %s", resolved.Path)
		default:
			return XMLDocumentSource{}, fmt.Errorf("unexpected content after root in %s", resolved.Path)
		}
	}
	digest := sha256.Sum256(data)
	return XMLDocumentSource{
		Source: resolved,
		SHA256: hex.EncodeToString(digest[:]),
	}, nil
}

func admittedNamespace(ns string) bool {
	return ns == "" || strings.EqualFold(ns, "x-schema:CIV4LSystemSchema.xml")
}
