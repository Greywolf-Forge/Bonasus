package lsystem

import (
	"fmt"
	"strings"
)

type AttributeDomains struct {
	Eras, Bonuses, Improvements []string
	ArtStyleCount               int
	TypesEnum                   func(string) int32
	Precision                   DefinitionPrecision
}

type AttributePayload struct {
	Class         string
	Mask          []bool
	AllowNone     bool
	Region, Water bool
	Key           string
	Value         string
	Values        []string
	Rotation      *RotationAttribute
}

func CompileAttribute(source LSystemSourceElement, domains AttributeDomains) (AttributePayload, error) {
	if !admittedNamespace(source.XMLName.Space) || source.XMLName.Local != "Attribute" || len(source.Children) != 0 {
		return AttributePayload{}, fmt.Errorf("requires a flat admitted Attribute element")
	}
	if len(source.Attributes) != 1 || source.Attributes[0].Name.Space != "" || source.Attributes[0].Name.Local != "Class" {
		return AttributePayload{}, fmt.Errorf("attribute requires one unqualified Class XML field")
	}
	class := source.Attributes[0].Value

	if class == "" || !ascii(class) || len(class) >= 1024 || !ascii(source.Text) || len(source.Text) >= 1024 {
		return AttributePayload{}, fmt.Errorf("attribute requires a class and ASCII text below 1024 bytes")
	}
	p := AttributePayload{}
	var err error
	switch {
	case strings.EqualFold(class, "Era"):
		p.Class = "Era"
		p.Mask, err = CompileEraMask(source.Text, domains.Eras)
	case strings.EqualFold(class, "ArtStyle"):
		p.Class = "ArtStyle"
		p.Mask, err = CompileArtStyleMask(source.Text, domains.ArtStyleCount, domains.TypesEnum)
	case strings.EqualFold(class, "Bonus"), strings.EqualFold(class, "Improvement"):
		names, all, none := domains.Bonuses, "BONUS_ALL", "NO_BONUS"
		p.Class = "Bonus"
		if strings.EqualFold(class, "Improvement") {
			names, all, none = domains.Improvements, "IMPROVEMENT_ALL", "NO_IMPROVEMENT"
			p.Class = "Improvement"
		}
		p.Mask = make([]bool, len(names))
		for _, word := range strings.Split(source.Text, ",") {
			token := strings.TrimPrefix(word, "!")
			switch {
			case strings.EqualFold(token, all):
				for i := range p.Mask {
					p.Mask[i] = true
				}
			case strings.EqualFold(token, none):
				p.AllowNone = true
			default:
				for i, name := range names {
					if strings.EqualFold(name, token) {
						p.Mask[i] = word == token
						break
					}
				}
			}
		}
	case strings.EqualFold(class, "RegionTest"):
		p.Class = "RegionTest"
		token := strings.ToUpper(source.Text)
		p.Region = token != "0" && token != "0NW"
		p.Water = token != "0NW" && token != "1NW"
	case strings.EqualFold(class, "Rotation"):
		p.Class = "Rotation"
		p.Rotation, err = compileRotationAttribute(source.Text, domains.Precision)
	case strings.EqualFold(class, "Scalar"), strings.EqualFold(class, "ScalarList"):
		value := source.Text
		if key, remainder, found := strings.Cut(value, ":"); found {
			p.Key, value = key, remainder
		}
		if strings.EqualFold(class, "Scalar") {
			p.Class, p.Value = "Scalar", value
		} else {
			p.Class = "ScalarList"
			p.Values = strings.Split(value, ",")
		}
	default:
		return AttributePayload{}, fmt.Errorf("unadmitted native attribute class %q", class)
	}
	if err != nil {
		return AttributePayload{}, fmt.Errorf("%s attribute: %w", p.Class, err)
	}
	return p, nil
}

func CompileAttributes(sources []LSystemSourceElement, domains AttributeDomains) ([]AttributePayload, error) {
	out := make([]AttributePayload, 0, len(sources))
	for i, source := range sources {
		p, err := CompileAttribute(source, domains)
		if err != nil {
			return nil, fmt.Errorf("attribute %d: %w", i, err)
		}
		out = append(out, p)
	}
	return out, nil
}
