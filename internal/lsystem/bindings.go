package lsystem

import (
	"fmt"
	"strings"
)

type DefinitionBindings struct {
	Source      XMLDocumentSource
	Nodes       []NodeBinding
	Productions []ProductionBinding
	Attributes  []LSystemSourceElement
	names       map[string]int
}

type NodeBinding struct {
	Name         string
	Declarations []int
	WidthText    *string
	HeightText   *string
	ArtRefs      []LSystemSourceElement
	Attributes   []LSystemSourceElement
	Productions  []int
}

type ProductionBinding struct {
	Name       string
	From       int
	To         []ToBinding
	ArtRefs    []LSystemSourceElement
	Attributes []LSystemSourceElement

	UnboundTransforms []LSystemSourceElement
}

type ToBinding struct {
	Node   int
	Source LSystemSourceElement
}

func (d DefinitionBindings) FindNode(name string) (int, bool) {
	i, ok := d.names[name]
	return i, ok
}

func BindDefinition(source LSystemSourceDocument) (DefinitionBindings, error) {
	d := DefinitionBindings{Source: source.Source, names: make(map[string]int)}
	if !admittedNamespace(source.Root.XMLName.Space) || !strings.EqualFold(source.Root.XMLName.Local, "LSystemInfos") {
		return DefinitionBindings{}, fmt.Errorf("unsupported L-System root %v", source.Root.XMLName)
	}
	ensure := func(name string) int {
		if i, ok := d.names[name]; ok {
			return i
		}
		i := len(d.Nodes)
		d.names[name] = i
		d.Nodes = append(d.Nodes, NodeBinding{Name: name})
		return i
	}
	for offset, record := range source.Root.Children {
		if !admittedNamespace(record.XMLName.Space) {
			return DefinitionBindings{}, fmt.Errorf("namespaced L-System record at %d", offset)
		}
		switch strings.ToLower(record.XMLName.Local) {
		case "lnode":
			name, err := requiredName(record, "Name")
			if err != nil {
				return DefinitionBindings{}, err
			}
			i := ensure(name)
			n := &d.Nodes[i]
			n.Declarations = append(n.Declarations, offset)

			n.WidthText, n.HeightText = nil, nil
			for _, child := range record.Children {
				if !admittedNamespace(child.XMLName.Space) {
					return DefinitionBindings{}, fmt.Errorf("namespaced node child")
				}
				switch strings.ToLower(child.XMLName.Local) {
				case "width":
					value := child.Text
					n.WidthText = &value
				case "height":
					value := child.Text
					n.HeightText = &value
				case "artref":
					n.ArtRefs = append(n.ArtRefs, child)
				case "attribute":
					n.Attributes = append(n.Attributes, child)
				default:
					return DefinitionBindings{}, fmt.Errorf("unadmitted node child %q", child.XMLName.Local)
				}
			}
		case "lproduction":
			from, err := requiredName(record, "From")
			if err != nil {
				return DefinitionBindings{}, err
			}
			p := ProductionBinding{From: ensure(from)}
			p.Name, _ = record.SourceAttribute("Name")
			for _, child := range record.Children {
				if !admittedNamespace(child.XMLName.Space) {
					return DefinitionBindings{}, fmt.Errorf("namespaced production child")
				}
				switch strings.ToLower(child.XMLName.Local) {
				case "to":
					name, err := requiredName(child, "Name")
					if err != nil {
						return DefinitionBindings{}, err
					}
					if name == from {
						return DefinitionBindings{}, fmt.Errorf("direct self-reference from %q", from)
					}
					p.To = append(p.To, ToBinding{Node: ensure(name), Source: child})
				case "artref":
					p.ArtRefs = append(p.ArtRefs, child)
				case "attribute":
					p.Attributes = append(p.Attributes, child)
				case "translate", "rotate", "scale":

					p.UnboundTransforms = append(p.UnboundTransforms, child)
				default:
					return DefinitionBindings{}, fmt.Errorf("unadmitted production child %q", child.XMLName.Local)
				}
			}
			d.Productions = append(d.Productions, p)
		case "attribute":
			d.Attributes = append(d.Attributes, record)
		default:
			return DefinitionBindings{}, fmt.Errorf("unadmitted L-System record %q", record.XMLName.Local)
		}
	}

	for i, p := range d.Productions {
		d.Nodes[p.From].Productions = append(d.Nodes[p.From].Productions, i)
	}
	return d, nil
}

func requiredName(e LSystemSourceElement, key string) (string, error) {
	name, ok := e.SourceAttribute(key)
	if !ok || name == "" || strings.ContainsAny(name, "\x00") {
		return "", fmt.Errorf("%s requires nonempty %s", e.XMLName.Local, key)
	}
	return name, nil
}

func ascii(s string) bool {
	for i := range s {
		if s[i] == 0 || s[i] > 127 {
			return false
		}
	}
	return true
}
