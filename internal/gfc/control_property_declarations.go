package gfc

const (
	StandardImageStyleProperty  = "GFC_Control_StandardImage_Style"
	DefaultControlStyleProperty = "GFC_Control_DefaultControl_Style"
	ArrowCursorProperty         = "GFC_Control_Cursor_Arrow"
	ControlThemeNamespace       = "GFC_Control_Theme"
)

func RegisterControlPropertyDeclarations(properties *PropertyIDs) error {
	for _, d := range []PropertyDeclaration{
		{Name: StandardImageStyleProperty, Signature: "p<c GPropertyInterface>", Namespaces: ControlThemeNamespace},
		{Name: DefaultControlStyleProperty, Signature: "p<c GPropertyInterface>", Namespaces: ControlThemeNamespace},
		{Name: ArrowCursorProperty, Signature: "p<c GCursor>", Namespaces: ControlThemeNamespace},
	} {
		if _, err := properties.Register(d); err != nil {
			return err
		}
	}
	return nil
}
