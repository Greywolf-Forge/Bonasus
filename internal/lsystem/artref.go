package lsystem

import (
	"fmt"
	"strings"
)

type ArtRefDefinition struct {
	Name, Group, Target string
	Transform           DefinitionTransform
	Attributes          []AttributePayload
}

func CompileArtRef(source LSystemSourceElement, domains AttributeDomains) (ArtRefDefinition, error) {
	if !admittedNamespace(source.XMLName.Space) || source.XMLName.Local != "ArtRef" || strings.TrimSpace(source.Text) != "" {
		return ArtRefDefinition{}, fmt.Errorf("requires an admitted ArtRef element")
	}
	if len(source.Attributes) != 1 || source.Attributes[0].Name.Space != "" || source.Attributes[0].Name.Local != "Name" {
		return ArtRefDefinition{}, fmt.Errorf("ArtRef requires one unqualified Name field")
	}
	name := source.Attributes[0].Value
	if !ascii(name) || len(name) >= 1024 {
		return ArtRefDefinition{}, fmt.Errorf("ArtRef Name requires ASCII below 1024 bytes")
	}
	out := ArtRefDefinition{Name: name, Target: name}
	if group, target, found := strings.Cut(name, ":"); found {
		out.Group, out.Target = group, target
	}
	var transforms, attributes []LSystemSourceElement
	for _, child := range source.Children {
		if strings.EqualFold(child.XMLName.Local, "Attribute") {

			attributes = append(attributes, child)
		} else {
			transforms = append(transforms, child)
		}
	}
	var err error
	out.Transform, err = CompileDefinitionTransform(transforms, domains.Precision)
	if err != nil {
		return ArtRefDefinition{}, fmt.Errorf("ArtRef transform: %w", err)
	}
	out.Attributes, err = CompileAttributes(attributes, domains)
	if err != nil {
		return ArtRefDefinition{}, fmt.Errorf("ArtRef attributes: %w", err)
	}
	return out, nil
}
