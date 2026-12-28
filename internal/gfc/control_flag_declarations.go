package gfc

import (
	"fmt"
	"slices"
)

const InvalidateControlProperty = "GFC_Control_Flag_Mask_InvalidateControl"

func RegisterControlFlagDeclarations(properties *PropertyIDs) error {
	register := func(name string) error {
		id, err := properties.Register(PropertyDeclaration{Name: name, Signature: "u64", Namespaces: ControlThemeNamespace})
		if err != nil {
			return err
		}

		d, ok := properties.Describe(id)
		typ, typed := d.Type.Describe()
		var theme uint16
		if !ok || !d.Complete || !typed || typ.Kind != 9 || !properties.Lookup(ControlThemeNamespace, &theme) || !slices.Contains(d.Namespaces, theme) {
			return fmt.Errorf("incompatible control flag declaration %s: %w", name, ErrPropertyType)
		}
		return nil
	}
	for _, group := range controlFlagNegotiationGroups {
		if err := register(group.property); err != nil {
			return err
		}
	}
	return register(InvalidateControlProperty)
}
